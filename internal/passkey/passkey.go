// Package passkey checks that the person unlocked the device, with WebAuthn. The private key
// never leaves the device, and the fingerprint or the face does not even reach the browser.
//
// It only has what the lock of the app needs. The person is already signed in when the key is
// created, so there is no attestation: what matters is that the same device answers later.
package passkey

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
)

// Site is where the keys work.
type Site struct {
	Origin string // such as https://app.example
	Host   string // such as app.example
}

// Answer is what the browser gives, for a new key or to prove that it has one.
type Answer struct {
	ClientData        []byte `json:"client_data"`        // JSON written by the browser
	AuthenticatorData []byte `json:"authenticator_data"` // written by the device
}

const (
	present  = 1 << 0
	verified = 1 << 2 // by fingerprint, face, or the code of the device
)

// CheckNew looks at the answer to navigator.credentials.create, and at the key that came with it.
func (s Site) CheckNew(challenge []byte, a Answer, key []byte) error {
	if _, err := parse(key); err != nil {
		return err
	}
	return s.check("webauthn.create", challenge, a)
}

// Check looks at the answer to navigator.credentials.get.
func (s Site) Check(challenge []byte, a Answer, signature, key []byte) error {
	if err := s.check("webauthn.get", challenge, a); err != nil {
		return err
	}
	public, err := parse(key)
	if err != nil {
		return err
	}
	data := sha256.Sum256(a.ClientData)
	sum := sha256.Sum256(append(bytes.Clone(a.AuthenticatorData), data[:]...))
	valid := false
	switch k := public.(type) {
	case *ecdsa.PublicKey:
		valid = ecdsa.VerifyASN1(k, sum[:], signature)
	case *rsa.PublicKey:
		valid = rsa.VerifyPKCS1v15(k, crypto.SHA256, sum[:], signature) == nil
	}
	if !valid {
		return errors.New("wrong signature")
	}
	return nil
}

func (s Site) check(kind string, challenge []byte, a Answer) error {
	var client struct {
		Type        string `json:"type"`
		Challenge   string `json:"challenge"`
		Origin      string `json:"origin"`
		CrossOrigin bool   `json:"crossOrigin"`
	}
	if err := json.Unmarshal(a.ClientData, &client); err != nil {
		return errors.New("the client data is not JSON")
	}
	got, err := base64.RawURLEncoding.DecodeString(client.Challenge)
	host := sha256.Sum256([]byte(s.Host))
	switch {
	case client.Type != kind:
		return errors.New("an answer to something else")
	case err != nil || len(challenge) < 16 || subtle.ConstantTimeCompare(got, challenge) != 1:
		return errors.New("an answer to another challenge")
	case client.Origin != s.Origin || client.CrossOrigin:
		return errors.New("an answer given to another site")
	case len(a.AuthenticatorData) < 37 || !bytes.Equal(a.AuthenticatorData[:32], host[:]):
		return errors.New("a key of another site")
	case a.AuthenticatorData[32]&present == 0 || a.AuthenticatorData[32]&verified == 0:
		return errors.New("the device did not check who it is")
	}
	return nil
}

// parse accepts ES256, which phones use, and RS256, of some computers with Windows.
func parse(key []byte) (any, error) {
	public, err := x509.ParsePKIXPublicKey(key)
	if err != nil {
		return nil, errors.New("not a public key")
	}
	switch k := public.(type) {
	case *ecdsa.PublicKey:
		if k.Curve == elliptic.P256() {
			return k, nil
		}
	case *rsa.PublicKey:
		if k.N.BitLen() >= 2048 {
			return k, nil
		}
	}
	return nil, errors.New("not a kind of key that the app accepts")
}
