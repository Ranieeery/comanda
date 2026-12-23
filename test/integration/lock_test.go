package integration

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"testing"
)

// finger stands for a device that recognizes the person.
type finger struct {
	c   *client
	key *ecdsa.PrivateKey
}

func newFinger(c *client) finger {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	must(c.t, err)
	return finger{c, key}
}

// answers gives what the browser would send after the person touches the device.
func (f finger) answers(kind string) fields {
	f.c.t.Helper()
	got := call[struct{ Challenge []byte }](f.c, http.StatusOK, "POST", "/api/lock/challenge", nil)
	host := sha256.Sum256([]byte("localhost"))
	return fields{
		"client_data": fmt.Appendf(nil, `{"type":"webauthn.%s","challenge":%q,"origin":"http://localhost:8090","crossOrigin":false}`,
			kind, base64.RawURLEncoding.EncodeToString(got.Challenge)),
		"authenticator_data": append(host[:], 5, 0, 0, 0, 0),
	}
}

func (f finger) lock() fields {
	key, err := x509.MarshalPKIXPublicKey(f.key.Public())
	must(f.c.t, err)
	return with(with(f.answers("create"), "credential", []byte("the credential")), "public_key", key)
}

func (f finger) open() fields {
	a := f.answers("get")
	data := sha256.Sum256(a["client_data"].([]byte))
	sum := sha256.Sum256(append(slices.Clone(a["authenticator_data"].([]byte)), data[:]...))
	signature, err := f.key.Sign(rand.Reader, sum[:], crypto.SHA256)
	must(f.c.t, err)
	return with(a, "signature", signature)
}

type lockState struct {
	Lock   []byte
	Locked bool
}

func (c *client) lockState() (s lockState) {
	c.t.Helper()
	all := call[map[string]any](c, http.StatusOK, "GET", "/api/me", nil)
	s.Locked = all["locked"].(bool)
	if text, on := all["lock"].(string); on {
		s.Lock, _ = base64.StdEncoding.DecodeString(text)
	}
	return s
}

func TestLock(t *testing.T) {
	t.Parallel()
	phone, s, db := newClient(t)
	admin := connect(t, db.admin)
	phone.want(noContent, "POST", "/api/auth/local")
	computer := &client{t: t, h: phone.h}
	computer.want(noContent, "POST", "/api/auth/local")
	mine, thief := newFinger(phone), newFinger(phone)
	pass := func(minutes int) {
		exec(t, admin, `UPDATE locks SET unlocked_until = unlocked_until - make_interval(mins => $1)`, minutes)
	}

	if got := phone.lockState(); got.Lock != nil || got.Locked {
		t.Errorf("before: %+v", got)
	}
	phone.want(http.StatusForbidden, "PUT", "/api/lock", jsonBody(t, with(mine.lock(), "client_data", []byte("{}"))))
	first := mine.lock()
	phone.want(noContent, "PUT", "/api/lock", jsonBody(t, first))
	phone.want(http.StatusForbidden, "PUT", "/api/lock", jsonBody(t, first)) // the challenge was used
	if got := phone.lockState(); string(got.Lock) != "the credential" || got.Locked {
		t.Errorf("on: %+v", got)
	}

	// Use keeps it open, and some minutes without it do not.
	pass(3)
	phone.want(http.StatusOK, "GET", "/api/accounts")
	pass(3)
	phone.want(http.StatusOK, "GET", "/api/accounts")
	pass(8)
	for _, call := range [][2]string{{"GET", "/api/accounts"}, {"GET", "/api/cycle?today=2026-12-23"}, {"GET", "/api/export?format=json"},
		{"DELETE", "/api/me"}, {"DELETE", "/api/lock"}, {"POST", "/api/auth/logout"}} {
		phone.want(http.StatusLocked, call[0], call[1])
	}
	phone.want(http.StatusLocked, "PUT", "/api/lock", jsonBody(t, thief.lock()))
	if !phone.lockState().Locked {
		t.Error("the app does not know that it is locked")
	}
	computer.want(http.StatusOK, "GET", "/api/accounts") // it has no lock

	phone.want(http.StatusForbidden, "POST", "/api/lock/open", jsonBody(t, thief.open()))
	late := mine.open()
	exec(t, admin, `UPDATE locks SET challenge_until = now()`)
	phone.want(http.StatusForbidden, "POST", "/api/lock/open", jsonBody(t, late))
	old := mine.open()
	mine.answers("get")
	phone.want(http.StatusForbidden, "POST", "/api/lock/open", jsonBody(t, old)) // a newer challenge took its place
	phone.want(http.StatusLocked, "GET", "/api/accounts")
	right := mine.open()
	phone.want(noContent, "POST", "/api/lock/open", jsonBody(t, right))
	phone.want(http.StatusOK, "GET", "/api/accounts")
	pass(8)
	phone.want(http.StatusForbidden, "POST", "/api/lock/open", jsonBody(t, right)) // a copy of the answer

	// Signing in again in the same browser does not take the lock away.
	phone.want(noContent, "POST", "/api/auth/local")
	phone.want(http.StatusLocked, "GET", "/api/accounts")
	phone.want(noContent, "POST", "/api/lock/open", jsonBody(t, mine.open()))
	phone.want(noContent, "DELETE", "/api/lock")
	pass(8)
	phone.want(http.StatusOK, "GET", "/api/accounts")
	computer.want(http.StatusForbidden, "POST", "/api/lock/open", jsonBody(t, right)) // without a lock

	phone.want(noContent, "PUT", "/api/lock", jsonBody(t, mine.lock()))
	bia := signIn(t, s, "bia")
	_, err := s.LockChallenge(t.Context(), bia)
	must(t, err)
	seesOnlyOwnRows(t, connect(t, db.app), bia.UserID, "locks", "user_id")
}

// Two people of the list share a phone, and one of them locked it.
func TestAnotherAccountDoesNotEndTheLock(t *testing.T) {
	t.Parallel()
	g := newFakeGoogle(t)
	db := migratedDatabase(t)
	b := &browser{t: t, h: g.app(open(t, db.app), "ana@example.com", "bia@example.com"), cookies: map[string]*http.Cookie{}}
	b.lands(b.start(g), "/")
	admin := connect(t, db.admin)
	exec(t, admin, `INSERT INTO locks (user_id, session_id, credential, public_key, unlocked_until) SELECT user_id, id, 'x', 'x', now() FROM sessions`)
	status := func() int { return b.get(site + "/api/accounts").StatusCode }
	if got := status(); got != http.StatusLocked {
		t.Fatalf("locked: %d", got)
	}
	ana := g.claims
	g.claims = maps.Clone(ana)
	back := b.start(g)
	g.claims["sub"], g.claims["email"] = "2", "bia@example.com"
	b.lands(back, "/")
	if got := status(); got != http.StatusLocked || count(t, db, `SELECT count(*) FROM sessions`) != 1 {
		t.Errorf("after another account: %d", got)
	}
	back = b.start(g)
	g.claims["sub"], g.claims["email"] = ana["sub"], ana["email"]
	b.lands(back, "/")
	if got := status(); got != http.StatusLocked {
		t.Errorf("after signing in again: %d", got)
	}

	// Who unlocked it can give the phone to someone else.
	exec(t, admin, `UPDATE locks SET unlocked_until = now() + interval '7 minutes'`)
	back = b.start(g)
	g.claims["sub"], g.claims["email"] = "2", "bia@example.com"
	b.lands(back, "/")
	if got := status(); got != http.StatusOK || count(t, db, `SELECT count(*) FROM locks`) != 0 {
		t.Errorf("after unlocking: %d", got)
	}
}
