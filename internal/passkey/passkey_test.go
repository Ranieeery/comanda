package passkey

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"testing"
)

var site = Site{Origin: "https://app.example", Host: "app.example"}

func answer(kind, challenge, origin, host string, flags byte, more string) Answer {
	sum := sha256.Sum256([]byte(host))
	return Answer{
		ClientData:        fmt.Appendf(nil, `{"type":%q,"challenge":%q,"origin":%q%s}`, kind, base64.RawURLEncoding.EncodeToString([]byte(challenge)), origin, more),
		AuthenticatorData: append(append(sum[:], flags), 0, 0, 0, 0),
	}
}

func sign(t *testing.T, key crypto.Signer, a Answer) []byte {
	t.Helper()
	data := sha256.Sum256(a.ClientData)
	sum := sha256.Sum256(append(append([]byte{}, a.AuthenticatorData...), data[:]...))
	signature, err := key.Sign(rand.Reader, sum[:], crypto.SHA256)
	if err != nil {
		t.Fatal(err)
	}
	return signature
}

func public(t *testing.T, key crypto.Signer) []byte {
	t.Helper()
	der, err := x509.MarshalPKIXPublicKey(key.Public())
	if err != nil {
		t.Fatal(err)
	}
	return der
}

func TestOnlyTheSameDeviceOpens(t *testing.T) {
	ec, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	other, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	big, _ := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	windows, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	const challenge = "0123456789abcdef0123456789abcdef"
	const get, create = "webauthn.get", "webauthn.create"
	good := answer(get, challenge, site.Origin, site.Host, 5, "")
	for name, c := range map[string]struct {
		answer    Answer
		key       crypto.Signer
		signer    crypto.Signer
		challenge string
		ok        bool
	}{
		"right":                 {good, ec, ec, challenge, true},
		"right, on Windows":     {good, windows, windows, challenge, true},
		"another key":           {good, ec, other, challenge, false},
		"another kind of key":   {good, big, big, challenge, false},
		"another challenge":     {good, ec, ec, "ffffffffffffffffffffffffffffffff", false},
		"no challenge":          {answer(get, "", site.Origin, site.Host, 5, ""), ec, ec, "", false},
		"for a new key":         {answer(create, challenge, site.Origin, site.Host, 5, ""), ec, ec, challenge, false},
		"another site":          {answer(get, challenge, "https://evil.example", site.Host, 5, ""), ec, ec, challenge, false},
		"inside another site":   {answer(get, challenge, site.Origin, site.Host, 5, `,"crossOrigin":true`), ec, ec, challenge, false},
		"key of another site":   {answer(get, challenge, site.Origin, "evil.example", 5, ""), ec, ec, challenge, false},
		"touched, not verified": {answer(get, challenge, site.Origin, site.Host, 1, ""), ec, ec, challenge, false},
		"nothing":               {Answer{}, ec, ec, challenge, false},
	} {
		err := site.Check([]byte(c.challenge), c.answer, sign(t, c.signer, c.answer), public(t, c.key))
		if (err == nil) != c.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
	signature := sign(t, ec, good)
	good.AuthenticatorData[36]++
	if site.Check([]byte(challenge), good, signature, public(t, ec)) == nil {
		t.Error("accepted data changed after the signature")
	}

	fresh := answer(create, challenge, site.Origin, site.Host, 5, "")
	if err := site.CheckNew([]byte(challenge), fresh, public(t, ec)); err != nil {
		t.Error(err)
	}
	for name, key := range map[string][]byte{"another kind": public(t, big), "garbage": []byte("x"), "none": nil} {
		if site.CheckNew([]byte(challenge), fresh, key) == nil {
			t.Errorf("accepted a new key: %s", name)
		}
	}
}
