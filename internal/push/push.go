// Package push sends notifications to browsers, through the push service of each one. The
// message is encrypted for the device (RFC 8291), so that service only sees that there was one.
package push

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// ErrGone means that the device does not accept notifications anymore.
var ErrGone = errors.New("the device gave up the notifications")

// Device is where a browser receives notifications.
type Device struct {
	Endpoint  string // an address of its push service, which works as a password
	PublicKey []byte // P-256, uncompressed
	Secret    []byte // 16 bytes
}

// Message is what the service worker shows. The lock screen shows it too, so it has no amounts.
type Message struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	Tag   string `json:"tag"` // a second message with the same one takes the place of the first
	URL   string `json:"url"` // what it opens
}

// NewKey identifies the app to the push services. The device only accepts messages signed with
// the key that it was given.
func NewKey() ([]byte, error) {
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	return key.Bytes(), nil
}

// PublicKey is what the browser needs to ask for an endpoint.
func PublicKey(key []byte) ([]byte, error) {
	private, err := ecdh.P256().NewPrivateKey(key)
	if err != nil {
		return nil, err
	}
	return private.PublicKey().Bytes(), nil
}

// The push services of the browsers. The endpoint comes from outside, and without this list
// someone could make the server send requests to an internal address.
var services = []string{
	"fcm.googleapis.com", "jmt17.google.com", // Chrome and the ones based on it
	".push.services.mozilla.com", ".push.apple.com", ".notify.windows.com",
}

// Check tells what is wrong with a device, by the name of the field.
func (d Device) Check() map[string]string {
	bad := map[string]string{}
	u, err := url.Parse(d.Endpoint)
	known := err == nil && u.Scheme == "https" && u.User == nil && u.Port() == "" && len(d.Endpoint) <= 1000 &&
		slices.ContainsFunc(services, func(s string) bool {
			return u.Host == s || (s[0] == '.' && strings.HasSuffix(u.Host, s))
		})
	if !known {
		bad["endpoint"] = "is not of a known push service"
	}
	if _, err := ecdh.P256().NewPublicKey(d.PublicKey); err != nil {
		bad["public_key"] = "is not a P-256 key"
	}
	if len(d.Secret) != 16 {
		bad["secret"] = "must have 16 bytes"
	}
	return bad
}

// Sender delivers the messages.
type Sender struct {
	Contact   string            // an https address where the push services can find who runs the app
	Transport http.RoundTripper // nil for the default one
}

// Send gives the message to the push service, which keeps it for half a day if the device is off.
func (s Sender) Send(ctx context.Context, key []byte, device Device, message Message) error {
	text, err := json.Marshal(message)
	if err != nil {
		return err
	}
	body, err := encrypt(text, device)
	if err != nil {
		return err
	}
	authorization, err := s.authorize(key, device.Endpoint, time.Now())
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, device.Endpoint, bytes.NewReader(body))
	if err != nil {
		return errors.New("the endpoint is not a URL") // the error would have it
	}
	req.Header.Set("Authorization", authorization)
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("TTL", "43200")
	client := http.Client{Transport: s.Transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		if e, ok := errors.AsType[*url.Error](err); ok { // it has the endpoint, which must not go to the log
			err = e.Err
		}
		return fmt.Errorf("push service: %w", err)
	}
	defer res.Body.Close()
	io.Copy(io.Discard, io.LimitReader(res.Body, 4<<10))
	switch {
	case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusGone:
		return ErrGone
	case res.StatusCode >= 300:
		return fmt.Errorf("the push service %s answered %d", req.URL.Host, res.StatusCode)
	}
	return nil
}

var b64 = base64.RawURLEncoding

// authorize signs who is sending, and to which service (VAPID, RFC 8292).
func (s Sender) authorize(key []byte, endpoint string, now time.Time) (string, error) {
	private, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), key)
	if err != nil {
		return "", err
	}
	public, err := PublicKey(key)
	if err != nil {
		return "", err
	}
	u, err := url.Parse(endpoint)
	if err != nil {
		return "", errors.New("the endpoint is not a URL")
	}
	claims, err := json.Marshal(map[string]any{
		"aud": u.Scheme + "://" + u.Host, "exp": now.Add(12 * time.Hour).Unix(), "sub": s.Contact,
	})
	if err != nil {
		return "", err
	}
	token := b64.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`)) + "." + b64.EncodeToString(claims)
	sum := sha256.Sum256([]byte(token))
	r, v, err := ecdsa.Sign(rand.Reader, private, sum[:])
	if err != nil {
		return "", err
	}
	signature := make([]byte, 64)
	r.FillBytes(signature[:32])
	v.FillBytes(signature[32:])
	return "vapid t=" + token + "." + b64.EncodeToString(signature) + ", k=" + b64.EncodeToString(public), nil
}

func encrypt(text []byte, device Device) ([]byte, error) {
	once, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	salt := make([]byte, 16)
	rand.Read(salt) // never fails
	return seal(text, device, once, salt)
}

// seal follows RFC 8291, in a single record.
func seal(text []byte, device Device, once *ecdh.PrivateKey, salt []byte) ([]byte, error) {
	const record = 4096
	if len(text) > 3000 { // the services accept at least 4096 bytes in all
		return nil, errors.New("the message is too long")
	}
	receiver, err := ecdh.P256().NewPublicKey(device.PublicKey)
	if err != nil {
		return nil, err
	}
	shared, err := once.ECDH(receiver)
	if err != nil {
		return nil, err
	}
	sender := once.PublicKey().Bytes()
	info := slices.Concat([]byte("WebPush: info\x00"), device.PublicKey, sender)
	material, err := hkdf.Key(sha256.New, shared, device.Secret, string(info), 32)
	if err != nil {
		return nil, err
	}
	key, err := hkdf.Key(sha256.New, material, salt, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdf.Key(sha256.New, material, salt, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	out := binary.BigEndian.AppendUint32(slices.Clone(salt), record)
	out = append(append(out, byte(len(sender))), sender...)
	return gcm.Seal(out, nonce, append(slices.Clone(text), 2), nil), nil // 2 marks the last record
}
