package integration

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Ranieeery/comanda/internal/push"
	"github.com/Ranieeery/comanda/internal/server"
	"github.com/Ranieeery/comanda/internal/store"
)

// phones stands for the push service, and for the devices behind it.
type phones struct {
	t      *testing.T
	mu     sync.Mutex
	key    *ecdh.PrivateKey // the same in every device
	shown  map[string][]push.Message
	answer map[string]int // of the push service, when not a success
}

func newPhones(t *testing.T) *phones {
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	must(t, err)
	return &phones{t: t, key: key, shown: map[string][]push.Message{}, answer: map[string]int{}}
}

var pushSecret = []byte("0123456789abcdef")

func (p *phones) device(name string) fields {
	return fields{"endpoint": "https://fcm.googleapis.com/fcm/send/" + name, "public_key": p.key.PublicKey().Bytes(), "secret": pushSecret}
}

// RoundTrip decrypts the message, as the browser does.
func (p *phones) RoundTrip(r *http.Request) (*http.Response, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	name := strings.TrimPrefix(r.URL.Path, "/fcm/send/")
	w := httptest.NewRecorder()
	if status := p.answer[name]; status != 0 {
		w.WriteHeader(status)
		return w.Result(), nil
	}
	body, err := io.ReadAll(r.Body)
	if err != nil || len(body) < 86 {
		return nil, errors.New("not a message")
	}
	salt, sender, sealed := body[:16], body[21:86], body[86:]
	from, err := ecdh.P256().NewPublicKey(sender)
	must(p.t, err)
	shared, err := p.key.ECDH(from)
	must(p.t, err)
	derive := func(secret, salt []byte, info string, size int) []byte {
		key, err := hkdf.Key(sha256.New, secret, salt, info, size)
		must(p.t, err)
		return key
	}
	material := derive(shared, pushSecret, "WebPush: info\x00"+string(p.key.PublicKey().Bytes())+string(sender), 32)
	block, err := aes.NewCipher(derive(material, salt, "Content-Encoding: aes128gcm\x00", 16))
	must(p.t, err)
	gcm, err := cipher.NewGCM(block)
	must(p.t, err)
	text, err := gcm.Open(nil, derive(material, salt, "Content-Encoding: nonce\x00", 12), sealed, nil)
	must(p.t, err)
	var m push.Message
	must(p.t, json.Unmarshal(text[:len(text)-1], &m))
	p.shown[name] = append(p.shown[name], m)
	w.WriteHeader(http.StatusCreated)
	return w.Result(), nil
}

// saw gives what a device showed since the last time, and forgets it.
func (p *phones) saw(name string) (all []string) {
	for _, m := range p.shown[name] {
		all = append(all, m.Title+": "+m.Body)
	}
	delete(p.shown, name)
	return all
}

type pushState struct {
	Key      []byte  `json:"key"`
	Endpoint *string `json:"endpoint"`
}

func (c *client) pushState() pushState {
	c.t.Helper()
	return call[pushState](c, http.StatusOK, "GET", "/api/push", nil)
}

func TestNotificationsOfASession(t *testing.T) {
	t.Parallel()
	p := newPhones(t)
	db := migratedDatabase(t)
	s := open(t, db.app)
	h := server.New(s, server.Options{LocalLogin: true, Push: push.Sender{Contact: "https://app.example", Transport: p}})
	phone, computer := &client{t: t, h: h}, &client{t: t, h: h}
	phone.want(noContent, "POST", "/api/auth/local")
	computer.want(noContent, "POST", "/api/auth/local")

	before := phone.pushState()
	if len(before.Key) != 65 || before.Endpoint != nil {
		t.Fatalf("before: %+v", before)
	}
	phone.want(http.StatusNotFound, "POST", "/api/push/test")
	bad := p.device("phone")
	bad["endpoint"] = "https://169.254.169.254/latest"
	phone.want(http.StatusUnprocessableEntity, "PUT", "/api/push", jsonBody(t, bad))
	phone.want(http.StatusUnprocessableEntity, "PUT", "/api/push", jsonBody(t, with(p.device("phone"), "secret", []byte("short"))))

	phone.want(noContent, "PUT", "/api/push", jsonBody(t, p.device("old")))
	phone.want(noContent, "PUT", "/api/push", jsonBody(t, p.device("phone"))) // the browser may change it
	if after := phone.pushState(); after.Endpoint == nil || !strings.HasSuffix(*after.Endpoint, "/phone") || !slices.Equal(after.Key, before.Key) {
		t.Errorf("after: %+v", after)
	}
	if other := computer.pushState(); other.Endpoint != nil || !slices.Equal(other.Key, before.Key) {
		t.Errorf("another session: %+v", other)
	}
	phone.want(noContent, "POST", "/api/push/test")
	if got := p.saw("phone"); len(got) != 1 || !strings.HasPrefix(got[0], "Avisos ligados: ") {
		t.Errorf("shown: %q", got)
	}

	// The push service is down, and later says that the device is gone.
	p.answer["phone"] = http.StatusServiceUnavailable
	phone.want(http.StatusInternalServerError, "POST", "/api/push/test")
	p.answer["phone"] = http.StatusGone
	phone.want(http.StatusNotFound, "POST", "/api/push/test")
	if phone.pushState().Endpoint != nil {
		t.Error("a device that is gone stayed")
	}

	phone.want(noContent, "PUT", "/api/push", jsonBody(t, p.device("phone")))
	phone.want(noContent, "DELETE", "/api/push")
	phone.want(noContent, "DELETE", "/api/push")
	if phone.pushState().Endpoint != nil {
		t.Error("still on")
	}
	phone.want(noContent, "PUT", "/api/push", jsonBody(t, p.device("phone")))
	phone.want(noContent, "POST", "/api/auth/logout")
	if n := count(t, db, `SELECT count(*) FROM push_devices`); n != 0 {
		t.Errorf("%d devices after signing out", n)
	}
}

func TestDailyNotifications(t *testing.T) {
	t.Parallel()
	ana, bia, db := twoUsers(t)
	admin := connect(t, db.admin)
	p := newPhones(t)
	s := open(t, db.app)
	options := server.Options{Push: push.Sender{Contact: "https://app.example", Transport: p}}
	run := func(at string) error {
		t.Helper()
		now, err := time.Parse(time.RFC3339, at)
		must(t, err)
		return server.Notify(t.Context(), s, options, now)
	}
	shows := func(name string, want ...string) {
		t.Helper()
		if got := p.saw(name); !slices.Equal(got, want) {
			t.Errorf("%s shows %q, want %q", name, got, want)
		}
	}

	card, bank := ana.card(1, 500000), ana.account("checking", "Conta")
	leo, rui := ana.person("Léo"), ana.person("Rui")
	ana.fixed(bank.ID, "Aluguel", 150000, 1, "2027-01")
	ana.fixed(bank.ID, "Luz", 9000, 2, "2027-01")
	ana.post("/api/transactions", with(purchase(card.ID, "2026-12-10", -9000, "Jantar"), "shares", []fields{share(leo, 3000), share(rui, 2000)}))
	other := call[store.Account](ana, http.StatusCreated, "POST", "/api/accounts", fields{"kind": "credit_card", "name": "Outro"})
	ana.post("/api/transactions", purchase(other.ID, "2026-12-10", -100, "Sem vencimento"))
	invoice := "Fatura " + card.Name
	ana.want(noContent, "PUT", "/api/push", jsonBody(t, p.device("ana")))
	bia.want(noContent, "PUT", "/api/push", jsonBody(t, p.device("bia")))

	must(t, run("2026-12-30T12:00:00Z"))
	shows("ana")
	must(t, run("2027-01-01T01:00:00Z"))  // still 31 December where Ana is
	shows("ana", "Vence amanhã: Aluguel") // the invoice waits for the next business day
	must(t, run("2026-12-31T20:00:00Z"))
	shows("ana") // already knows

	// The push service is down for a day, and nobody is late before the end of the due date.
	p.answer["ana"] = http.StatusInternalServerError
	if err := run("2027-01-01T12:00:00Z"); err == nil || strings.Contains(err.Error(), "send/ana") {
		t.Errorf("a failure gives %v", err)
	}
	delete(p.answer, "ana")
	must(t, run("2027-01-02T12:00:00Z"))
	shows("ana", "Vence hoje: Luz")
	must(t, run("2027-01-03T12:00:00Z"))
	shows("ana", "Vence amanhã: "+invoice)
	must(t, run("2027-01-04T12:00:00Z"))
	shows("ana") // the last day to pay
	must(t, run("2027-01-05T12:00:00Z"))
	shows("ana", "Comandas em atraso: Léo e Rui")
	must(t, run("2027-01-06T12:00:00Z"))
	shows("ana")

	// Who paid is not late, and the other one is remembered once a month.
	ana.post("/api/transactions", fields{"id": purchase(bank.ID, "", 0, "")["id"], "account_id": bank.ID, "date": "2027-01-05", "amount_cents": 2000, "description": "Pix", "kind": "repayment", "person_id": rui.ID})
	must(t, run("2027-02-04T12:00:00Z"))
	p.saw("ana")
	must(t, run("2027-02-05T12:00:00Z"))
	shows("ana", "Comanda em atraso: Léo")
	shows("bia") // none of this is hers

	// Without a valid session, there is nothing more to show.
	exec(t, admin, `UPDATE push_devices SET notified_on = NULL`)
	exec(t, admin, `UPDATE sessions SET expires_at = now() - interval '1 second'`)
	must(t, run("2027-02-05T12:00:00Z"))
	shows("ana")
	exec(t, admin, `UPDATE sessions SET expires_at = now() + interval '1 day', access = sha256('left the list')`)
	options.Google = &server.GoogleLogin{ClientSecret: "secret", AllowedEmails: []string{"ana@example.com"}}
	must(t, run("2027-02-05T12:00:00Z"))
	shows("ana")

	// A device that is gone is forgotten, without being an error.
	options.Google = nil
	exec(t, admin, `UPDATE sessions SET access = NULL`)
	p.answer["ana"] = http.StatusGone
	must(t, run("2027-02-05T12:00:00Z"))
	if n := count(t, db, `SELECT count(*) FROM push_devices`); n != 1 {
		t.Errorf("%d devices", n)
	}
	conn := connect(t, db.app)
	for _, table := range []string{"push_keys", "push_devices"} {
		seesOnlyOwnRows(t, conn, bia.user().ID, table, "user_id")
	}
}

func TestNoticesBetweenTwoPeople(t *testing.T) {
	t.Parallel()
	p := newPhones(t)
	s := open(t, migratedDatabase(t).app)
	sender := push.Sender{Contact: "https://app.example", Transport: p}
	all := signUp(t, s, server.New(s, server.Options{LocalLogin: true, Push: sender}), "ana", "bia")
	ana, bia := all[0], all[1]
	card, person, _ := lender(t, ana)
	id := bia.accept(http.StatusCreated, ana.invite(person), false, now)
	mine, hers := "/api/owed/"+id.String(), "/api/people/"+person.ID.String()
	shows := func(name string, want ...string) {
		t.Helper()
		if got := p.saw(name); !slices.Equal(got, want) {
			t.Errorf("%s shows %q, want %q", name, got, want)
		}
	}
	run := func(at string) {
		t.Helper()
		now, err := time.Parse(time.RFC3339, at)
		must(t, err)
		must(t, server.Notify(t.Context(), s, server.Options{LocalLogin: true, Push: sender}, now))
	}

	bia.put(noContent, mine+"/hiding", fields{"hides": true}) // nobody has a device yet
	ana.put(noContent, "/api/push", p.device("ana"))
	bia.put(noContent, "/api/push", p.device("bia"))

	claim := fields{"id": uuid.New(), "amount_cents": 1000, "date": now}
	bia.put(noContent, mine+"/claim", claim)
	bia.put(noContent, mine+"/claim", claim) // the answer was lost
	shows("ana", "bia avisou que pagou: Confira e confirme.")
	refuse := fields{"id": claim["id"], "received": false, "account_id": nil, "transaction_id": nil, "description": ""}
	ana.put(noContent, hers+"/claim", refuse)
	ana.put(noContent, hers+"/claim", refuse)
	shows("bia", "ana não encontrou o pagamento: Confira o Pix antes de avisar de novo.")
	bia.want(noContent, "DELETE", mine+"/claim")

	ana.put(noContent, hers+"/shown", fields{"today": now})
	ana.put(noContent, hers+"/shown", fields{"today": now}) // there is nothing more to tell
	shows("bia", "ana avisou o valor: Toque para ver a comanda.")

	// What was told is not news when the invoice closes. What came later is.
	run("2026-12-24T12:00:00Z")
	shows("bia")
	ana.post("/api/transactions", with(purchase(card.ID, "2026-12-22", -500, "Pão"), "shares", []fields{share(person, 500)}))
	run("2026-12-25T12:00:00Z")
	shows("bia", "Já dá para ver o valor: A fatura da comanda com ana fechou.")
	run("2026-12-26T12:00:00Z")
	shows("bia")
	run("2027-01-03T12:00:00Z")
	shows("bia", "Vence amanhã: Comanda com ana")
	p.saw("ana")

	// A failure of the push service does not lose the claim.
	p.answer["ana"] = http.StatusInternalServerError
	bia.put(noContent, mine+"/claim", with(claim, "id", uuid.New()))
	if ana.tab(person, now).Person.Link.Claim == nil {
		t.Error("the claim was lost")
	}
	p.answer["ana"] = http.StatusGone
	bia.put(noContent, mine+"/claim", with(claim, "id", uuid.New()))
	if ana.pushState().Endpoint != nil {
		t.Error("a device that is gone stayed")
	}
}
