package push

import (
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net/http"
	"strings"
	"testing"
	"time"
)

func decode(t *testing.T, text string) []byte {
	t.Helper()
	b, err := b64.DecodeString(text)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The keys of the example in RFC 8291.
func example(t *testing.T) Device {
	return Device{
		Endpoint:  "https://fcm.googleapis.com/fcm/send/abc",
		PublicKey: decode(t, "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4"),
		Secret:    decode(t, "BTBZMqHH6r4Tts7J_aSIgg"),
	}
}

func TestEncryptsAsTheStandard(t *testing.T) {
	once, err := ecdh.P256().NewPrivateKey(decode(t, "yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := seal([]byte("When I grow up, I want to be a watermelon"), example(t), once, decode(t, "DGv6ra1nlYgDCS1FRnbzlw"))
	if err != nil {
		t.Fatal(err)
	}
	want := "DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPTpK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN"
	if b64.EncodeToString(got) != want {
		t.Errorf("got %s", b64.EncodeToString(got))
	}
}

type service func(*http.Request) (int, error)

func (s service) RoundTrip(r *http.Request) (*http.Response, error) {
	status, err := s(r)
	if err != nil {
		return nil, err
	}
	return &http.Response{StatusCode: status, Header: http.Header{"Location": {"http://127.0.0.1/"}}, Body: io.NopCloser(strings.NewReader("no")), Request: r}, nil
}

func TestSend(t *testing.T) {
	key, err := NewKey()
	if err != nil {
		t.Fatal(err)
	}
	var sent *http.Request
	status, broken := http.StatusCreated, error(nil)
	requests := 0
	s := Sender{Contact: "https://app.example", Transport: service(func(r *http.Request) (int, error) {
		sent = r
		requests++
		return status, broken
	})}
	if err := s.Send(t.Context(), key, example(t), Message{Title: "Oi"}); err != nil {
		t.Fatal(err)
	}

	// The signature is of the key given to the browser, for this service, and not for long.
	token, public, _ := strings.Cut(strings.TrimPrefix(sent.Header.Get("Authorization"), "vapid t="), ", k=")
	parts := strings.Split(token, ".")
	signer, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), decode(t, public))
	if err != nil {
		t.Fatal(err)
	}
	signature := decode(t, parts[2])
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if !ecdsa.Verify(signer, sum[:], new(big.Int).SetBytes(signature[:32]), new(big.Int).SetBytes(signature[32:])) {
		t.Error("wrong signature")
	}
	var claims struct {
		Aud, Sub string
		Exp      int64
	}
	if err := json.Unmarshal(decode(t, parts[1]), &claims); err != nil {
		t.Fatal(err)
	}
	if left := time.Until(time.Unix(claims.Exp, 0)); claims.Aud != "https://fcm.googleapis.com" || claims.Sub != s.Contact || left <= 0 || left > 24*time.Hour {
		t.Errorf("claims: %+v", claims)
	}

	for _, code := range []int{http.StatusNotFound, http.StatusGone} {
		status = code
		if err := s.Send(t.Context(), key, example(t), Message{}); !errors.Is(err, ErrGone) {
			t.Errorf("%d: %v", code, err)
		}
	}
	// The address works as a password, so it stays out of the errors. A redirect is not followed.
	requests = 0
	for _, code := range []int{http.StatusFound, http.StatusTemporaryRedirect, http.StatusForbidden, http.StatusInternalServerError} {
		status = code
		if err := s.Send(t.Context(), key, example(t), Message{}); err == nil || errors.Is(err, ErrGone) || strings.Contains(err.Error(), "abc") {
			t.Errorf("%d: %v", code, err)
		}
	}
	if requests != 4 {
		t.Errorf("%d requests", requests)
	}
	broken = errors.New("no route")
	if err := s.Send(t.Context(), key, example(t), Message{}); !errors.Is(err, broken) || strings.Contains(err.Error(), "abc") {
		t.Error(err)
	}
}

func TestOnlyKnownPushServices(t *testing.T) {
	for endpoint, ok := range map[string]bool{
		"https://fcm.googleapis.com/fcm/send/abc":                  true,
		"https://updates.push.services.mozilla.com/wpush/v2/abc":   true,
		"https://web.push.apple.com/abc":                           true,
		"https://wns2-bn3p.notify.windows.com/w/?token=abc":        true,
		"http://fcm.googleapis.com/fcm/send/abc":                   false,
		"https://fcm.googleapis.com:8443/abc":                      false,
		"https://fcm.googleapis.com@127.0.0.1/abc":                 false,
		"https://user@fcm.googleapis.com/abc":                      false,
		"https://evilpush.apple.com/abc":                           false,
		"https://fcm.googleapis.com.evil.example/abc":              false,
		"https://169.254.169.254/computeMetadata/v1/":              false,
		"https://metadata.google.internal/":                        false,
		"":                                                         false,
		"https://web.push.apple.com/" + strings.Repeat("a", 1_000): false,
	} {
		d := example(t)
		d.Endpoint = endpoint
		if bad := d.Check(); (len(bad) == 0) != ok {
			t.Errorf("%.60s: %v", endpoint, bad)
		}
	}
	if bad := (Device{Endpoint: example(t).Endpoint, PublicKey: make([]byte, 65), Secret: make([]byte, 15)}).Check(); len(bad) != 2 {
		t.Errorf("wrong keys: %v", bad)
	}
}
