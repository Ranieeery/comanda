package integration

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"

	"github.com/Ranieeery/comanda/internal/server"
	"github.com/Ranieeery/comanda/internal/store"
)

// fakeGoogle gives out the identity in claims, signed like the real one, to whoever brings back
// the code and the proof (PKCE) of the login that it saw start.
type fakeGoogle struct {
	*httptest.Server
	t         *testing.T
	key       *rsa.PrivateKey
	challenge string
	claims    map[string]any
}

func newFakeGoogle(t *testing.T) *fakeGoogle {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	must(t, err)
	g := &fakeGoogle{t: t, key: key}
	public := map[string]any{"keys": []any{map[string]string{
		"kty": "RSA", "alg": "RS256", "use": "sig", "kid": "k", "e": "AQAB",
		"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
	}}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /certs", func(w http.ResponseWriter, _ *http.Request) { json.NewEncoder(w).Encode(public) })
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		proof := sha256.Sum256([]byte(r.FormValue("code_verifier")))
		id, secret, _ := r.BasicAuth()
		if id == "" {
			id, secret = r.FormValue("client_id"), r.FormValue("client_secret")
		}
		w.Header().Set("Content-Type", "application/json")
		if r.FormValue("code") != "the-code" || id != "comanda" || secret != "secret" ||
			base64.RawURLEncoding.EncodeToString(proof[:]) != g.challenge {
			w.WriteHeader(http.StatusBadRequest)
			w.Write([]byte(`{"error":"invalid_grant"}`))
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"access_token": "x", "token_type": "Bearer", "id_token": g.sign()})
	})
	g.Server = httptest.NewServer(mux)
	t.Cleanup(g.Close)
	return g
}

func (g *fakeGoogle) sign() string {
	claims, err := json.Marshal(g.claims)
	if err != nil {
		panic(err)
	}
	encode := base64.RawURLEncoding.EncodeToString
	text := encode([]byte(`{"alg":"RS256","kid":"k","typ":"JWT"}`)) + "." + encode(claims)
	sum := sha256.Sum256([]byte(text))
	signature, err := rsa.SignPKCS1v15(rand.Reader, g.key, crypto.SHA256, sum[:])
	if err != nil {
		panic(err)
	}
	return text + "." + encode(signature)
}

// browser keeps every cookie, unlike client.
type browser struct {
	t       *testing.T
	h       http.Handler
	cookies map[string]*http.Cookie
}

func (b *browser) get(address string) *http.Response {
	b.t.Helper()
	r := httptest.NewRequest("GET", address, nil)
	for _, c := range b.cookies {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	b.h.ServeHTTP(w, r)
	res := w.Result()
	followsContract(b.t, r, nil, res)
	for _, c := range res.Cookies() {
		b.cookies[c.Name] = c
		if c.MaxAge < 0 {
			delete(b.cookies, c.Name)
		}
	}
	return res
}

const site = "https://comanda.example.com"

func newBrowser(t *testing.T, g *fakeGoogle) *browser {
	t.Helper()
	return &browser{t: t, h: g.app(open(t, migratedDatabase(t).app), "ana@example.com"), cookies: map[string]*http.Cookie{}}
}

// app lets in the people in the list.
func (g *fakeGoogle) app(db *store.Store, emails ...string) http.Handler {
	public, err := url.Parse(site)
	must(g.t, err)
	return server.New(db, server.Options{Secure: true, Google: &server.GoogleLogin{
		ClientID: "comanda", ClientSecret: "secret", AllowedEmails: emails, PublicURL: public,
		Provider: oidc.ProviderConfig{
			IssuerURL: g.URL, AuthURL: g.URL + "/auth", TokenURL: g.URL + "/token", JWKSURL: g.URL + "/certs",
			Algorithms: []string{oidc.RS256},
		},
	}})
}

// start goes to Google and returns the address that Google would send the person back to.
func (b *browser) start(g *fakeGoogle) string {
	b.t.Helper()
	res := b.get(site + "/api/auth/google")
	to, err := res.Location()
	must(b.t, err)
	sent := to.Query()
	if res.StatusCode != http.StatusSeeOther || !strings.HasPrefix(to.String(), g.URL+"/auth?") ||
		sent.Get("redirect_uri") != site+"/api/auth/google/callback" || sent.Get("code_challenge_method") != "S256" {
		b.t.Fatalf("went to %d %s", res.StatusCode, to)
	}
	g.challenge = sent.Get("code_challenge")
	now := time.Now()
	g.claims = map[string]any{
		"iss": g.URL, "aud": "comanda", "sub": "1", "nonce": sent.Get("nonce"), "iat": now.Unix(), "exp": now.Add(time.Hour).Unix(),
		"email": "Ana@Example.com", "email_verified": true, "name": "Ana",
	}
	return site + "/api/auth/google/callback?code=the-code&state=" + url.QueryEscape(sent.Get("state"))
}

// lands checks where the person ends up, and whether they are signed in.
func (b *browser) lands(back, want string) {
	b.t.Helper()
	res := b.get(back)
	if got := res.Header.Get("Location"); res.StatusCode != http.StatusSeeOther || got != want {
		b.t.Errorf("landed on %d %q, want %q", res.StatusCode, got, want)
	}
	status := http.StatusUnauthorized
	if want == "/" {
		status = http.StatusOK
	}
	if res := b.get(site + "/api/me"); res.StatusCode != status {
		b.t.Errorf("after landing on %q, /api/me answers %d", want, res.StatusCode)
	}
}

func TestGoogleLogin(t *testing.T) {
	t.Parallel()
	g := newFakeGoogle(t)
	b := newBrowser(t, g)
	back := b.start(g)
	if c := b.cookies["__Host-login"]; c == nil || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.MaxAge != 600 {
		t.Errorf("login cookie: %+v", c)
	}
	b.lands(back, "/")
	if c := b.cookies["__Host-session"]; c == nil || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode {
		t.Errorf("session cookie: %+v", c)
	}
	me := func() (user struct{ ID, Name, Timezone string }) {
		must(t, json.NewDecoder(b.get(site+"/api/me").Body).Decode(&user))
		return user
	}
	first := me()
	if first.Name != "Ana" {
		t.Errorf("signed in as %+v", first)
	}

	// The same address, taken from the history, does nothing.
	clear(b.cookies)
	b.lands(back, "/?login=expired")

	// The user is the account at Google, whatever happens to its name.
	back = b.start(g)
	g.claims["name"] = "Ana Maria"
	b.lands(back, "/")
	if again := me(); again.ID != first.ID {
		t.Errorf("a second login created %v, the first was %v", again, first)
	}
	back = b.start(g)
	g.claims["sub"] = "2"
	b.lands(back, "/")
	if other := me(); other.ID == first.ID {
		t.Error("another account at Google signed in as Ana")
	}
}

func TestGoogleLoginIsRefused(t *testing.T) {
	t.Parallel()
	other, err := rsa.GenerateKey(rand.Reader, 2048)
	must(t, err)

	claim := func(name string, value any) func(*fakeGoogle, *browser, string) string {
		return func(g *fakeGoogle, _ *browser, back string) string {
			g.claims[name] = value
			return back
		}
	}
	for name, c := range map[string]struct {
		change func(g *fakeGoogle, b *browser, back string) string
		want   string
	}{
		"email out of the list": {claim("email", "bia@example.com"), "denied"},
		"email not verified":    {claim("email_verified", false), "denied"},
		"no email":              {claim("email", nil), "denied"},
		"for another app":       {claim("aud", "another"), "failed"},
		"from another issuer":   {claim("iss", "https://evil.example"), "failed"},
		"for another login":     {claim("nonce", "another"), "failed"},
		"expired identity":      {claim("exp", time.Now().Add(-time.Hour).Unix()), "failed"},
		"forged signature": {func(g *fakeGoogle, _ *browser, back string) string {
			g.key = other
			return back
		}, "failed"},
		"wrong code": {func(_ *fakeGoogle, _ *browser, back string) string {
			return strings.Replace(back, "the-code", "stolen", 1)
		}, "failed"},
		"wrong proof": {func(g *fakeGoogle, _ *browser, back string) string {
			g.challenge = "another"
			return back
		}, "failed"},
		"another state": {func(_ *fakeGoogle, _ *browser, back string) string { return back + "x" }, "expired"},
		"started in another browser": {func(_ *fakeGoogle, b *browser, back string) string {
			clear(b.cookies)
			return back
		}, "expired"},
		"empty state and cookie": {func(_ *fakeGoogle, b *browser, _ string) string {
			b.cookies["__Host-login"].Value = ".."
			return site + "/api/auth/google/callback?code=the-code"
		}, "expired"},
		"cancelled": {func(_ *fakeGoogle, _ *browser, back string) string {
			return strings.Replace(back, "code=the-code", "error=access_denied", 1)
		}, "cancelled"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			g := newFakeGoogle(t)
			b := newBrowser(t, g)
			b.lands(c.change(g, b, b.start(g)), "/?login="+c.want)
			if _, kept := b.cookies["__Host-login"]; kept && c.want != "expired" {
				t.Errorf("cookies left: %v", b.cookies)
			}
		})
	}
}

func TestGoogleLoginInTwoTabs(t *testing.T) {
	t.Parallel()
	g := newFakeGoogle(t)
	b := newBrowser(t, g)
	first := b.start(g)
	second := b.start(g)
	b.lands(first, "/?login=expired")
	b.lands(second, "/")
}

func TestGoogleLoginStartsAtThePublicAddress(t *testing.T) {
	t.Parallel()
	b := newBrowser(t, newFakeGoogle(t))
	res := b.get("https://another.example.com/api/auth/google")
	if got := res.Header.Get("Location"); got != site+"/api/auth/google" || len(b.cookies) != 0 {
		t.Errorf("went to %q with %v", got, b.cookies)
	}
}

func TestSignInMethods(t *testing.T) {
	t.Parallel()
	local, _, _ := newClient(t)
	b := newBrowser(t, newFakeGoogle(t))
	for want, res := range map[string]*http.Response{
		`{"google":false,"local":true}`: local.do("GET", "/api/auth/methods"),
		`{"google":true,"local":false}`: b.get(site + "/api/auth/methods"),
	} {
		var got json.RawMessage
		must(t, json.NewDecoder(res.Body).Decode(&got))
		if string(got) != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}
	local.want(http.StatusNotFound, "GET", "/api/auth/google")
}

// Whoever leaves the list is out at once, and not only at the next login.
func TestLeavingTheListEndsTheSessions(t *testing.T) {
	t.Parallel()
	g := newFakeGoogle(t)
	db := migratedDatabase(t)
	s := open(t, db.app)
	b := &browser{t: t, h: g.app(s, "bia@example.com", "ana@example.com"), cookies: map[string]*http.Cookie{}}
	b.lands(b.start(g), "/")
	cookies := maps.Clone(b.cookies)

	b.h = g.app(s, "ana@example.com", "leo@example.com") // the list changed, but not for Ana
	if res := b.get(site + "/api/me"); res.StatusCode != http.StatusOK {
		t.Errorf("Ana is still in the list, and got %d", res.StatusCode)
	}
	b.h = g.app(s, "leo@example.com")
	if res := b.get(site + "/api/me"); res.StatusCode != http.StatusUnauthorized {
		t.Errorf("Ana left the list, and got %d", res.StatusCode)
	}
	b.h, b.cookies = g.app(s, "ana@example.com"), cookies // back in the list, but the old session is over
	if res := b.get(site + "/api/me"); res.StatusCode != http.StatusUnauthorized {
		t.Errorf("the old session came back: %d", res.StatusCode)
	}

	// The database cannot tell the emails, and a session from before this check has to sign in again.
	b.lands(b.start(g), "/")
	if n := count(t, db, `SELECT count(*) FROM sessions WHERE access IS NOT NULL AND access <> sha256('ana@example.com')`); n != 1 {
		t.Errorf("%d sessions with who was let in", n)
	}
	exec(t, connect(t, db.admin), `UPDATE sessions SET access = NULL`)
	if res := b.get(site + "/api/me"); res.StatusCode != http.StatusUnauthorized {
		t.Errorf("a session without a known email got %d", res.StatusCode)
	}
}
