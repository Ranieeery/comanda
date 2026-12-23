package server

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/Ranieeery/comanda/internal/store"
)

// GoogleLogin lets in the people whose verified email is in the list.
type GoogleLogin struct {
	ClientID, ClientSecret string
	AllowedEmails          []string // in lower case
	PublicURL              *url.URL
	Provider               oidc.ProviderConfig // Google, or a stand-in during the tests
}

// Google publishes these addresses, and keeping them here avoids a request on every start:
// https://accounts.google.com/.well-known/openid-configuration
var Google = oidc.ProviderConfig{
	IssuerURL:  "https://accounts.google.com",
	AuthURL:    "https://accounts.google.com/o/oauth2/v2/auth",
	TokenURL:   "https://oauth2.googleapis.com/token",
	JWKSURL:    "https://www.googleapis.com/oauth2/v3/certs",
	Algorithms: []string{oidc.RS256},
}

const (
	googlePath    = "/api/auth/google"
	loginLifetime = 10 * time.Minute
)

type googleLogin struct {
	*server
	GoogleLogin
	oauth    oauth2.Config
	verifier *oidc.IDTokenVerifier
	client   *http.Client
}

func (s *server) googleRoutes(mux *http.ServeMux, config GoogleLogin) {
	client := &http.Client{Timeout: 10 * time.Second}
	provider := config.Provider.NewProvider(oidc.ClientContext(context.Background(), client))
	g := &googleLogin{
		server: s, GoogleLogin: config, client: client,
		verifier: provider.Verifier(&oidc.Config{ClientID: config.ClientID}),
		oauth: oauth2.Config{
			ClientID: config.ClientID, ClientSecret: config.ClientSecret, Endpoint: provider.Endpoint(),
			RedirectURL: config.PublicURL.JoinPath(googlePath, "callback").String(),
			Scopes:      []string{oidc.ScopeOpenID, "email", "profile"},
		},
	}
	s.access = config.access()
	mux.HandleFunc("GET "+googlePath, s.limitLogin(g.start))
	mux.HandleFunc("GET "+googlePath+"/callback", s.limitLogin(g.callback))
}

// accessOf identifies an email without revealing it to whoever reads the database.
func (g GoogleLogin) accessOf(email string) []byte {
	mac := hmac.New(sha256.New, []byte(g.ClientSecret))
	mac.Write([]byte("access:" + strings.ToLower(email)))
	return mac.Sum(nil)
}

// access has who may be in today.
func (g GoogleLogin) access() map[string]bool {
	all := map[string]bool{}
	for _, email := range g.AllowedEmails {
		all[string(g.accessOf(email))] = true
	}
	return all
}

// start sends the browser to Google. The cookie ties the answer to this browser, so nobody can
// sign a person in with someone else's account.
func (g *googleLogin) start(w http.ResponseWriter, r *http.Request) {
	if r.Host != g.PublicURL.Host { // Google comes back to the public address, and so must the cookie
		http.Redirect(w, r, g.PublicURL.JoinPath(googlePath).String(), http.StatusSeeOther)
		return
	}
	state, nonce, verifier := rand.Text(), rand.Text(), oauth2.GenerateVerifier()
	g.setCookie(w, loginCookie, state+"."+nonce+"."+verifier, int(loginLifetime.Seconds()))
	http.Redirect(w, r, g.oauth.AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier),
		oauth2.SetAuthURLParam("prompt", "select_account")), http.StatusSeeOther)
}

// callback receives the person back from Google. Each outcome is a word that the sign-in screen
// knows how to explain.
func (g *googleLogin) callback(w http.ResponseWriter, r *http.Request) {
	var saved string
	if cookie, err := r.Cookie(g.cookieName(loginCookie)); err == nil {
		saved = cookie.Value
	}
	token, outcome, err := g.signIn(r, saved)
	if outcome != "expired" { // the cookie works once, but an unrelated answer must not spend it
		g.setCookie(w, loginCookie, "", -1)
	}
	if err != nil {
		slog.WarnContext(r.Context(), "google login refused", "outcome", outcome, "error", err)
		http.Redirect(w, r, "/?login="+outcome, http.StatusSeeOther)
		return
	}
	if err := g.startSession(w, r, token); errors.Is(err, errLocked) {
		http.Redirect(w, r, "/", http.StatusSeeOther) // back to the lock
		return
	} else if err != nil {
		slog.ErrorContext(r.Context(), "the session did not start", "error", err)
		http.Redirect(w, r, "/?login=failed", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (g *googleLogin) signIn(r *http.Request, saved string) (token, outcome string, err error) {
	query := r.URL.Query()
	parts := strings.Split(saved, ".")
	if len(parts) != 3 || parts[0] == "" || subtle.ConstantTimeCompare([]byte(query.Get("state")), []byte(parts[0])) != 1 {
		return "", "expired", errors.New("the answer does not belong to a login started here")
	}
	nonce, verifier := parts[1], parts[2]
	if query.Get("error") != "" {
		return "", "cancelled", errors.New("google did not authorize")
	}

	ctx := oidc.ClientContext(r.Context(), g.client)
	answer, err := g.oauth.Exchange(ctx, query.Get("code"), oauth2.VerifierOption(verifier))
	if err != nil {
		return "", "failed", err
	}
	raw, _ := answer.Extra("id_token").(string)
	id, err := g.verifier.Verify(ctx, raw) // signature, issuer, audience and expiration
	if err != nil {
		return "", "failed", err
	}
	if subtle.ConstantTimeCompare([]byte(id.Nonce), []byte(nonce)) != 1 {
		return "", "failed", errors.New("the identity was issued for another login")
	}
	var person struct {
		Email    string `json:"email"`
		Verified bool   `json:"email_verified"`
		Name     string `json:"name"`
	}
	if err := id.Claims(&person); err != nil {
		return "", "failed", err
	}
	// The error does not say who tried: logs carry no emails.
	if !person.Verified || !slices.Contains(g.AllowedEmails, strings.ToLower(person.Email)) {
		return "", "denied", errors.New("the email is not in the list")
	}
	if person.Name == "" {
		person.Name = person.Email
	}
	token, err = g.db.SignIn(ctx, "google", id.Subject, person.Name, store.Login{Device: device(r.UserAgent()), Access: g.accessOf(person.Email)})
	if err != nil {
		return "", "failed", err
	}
	return token, "", nil
}
