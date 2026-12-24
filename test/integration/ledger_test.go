package integration

import (
	"bytes"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/Ranieeery/comanda/internal/server"
	"github.com/Ranieeery/comanda/internal/store"
)

type fields map[string]any

func withBody(body string) func(*http.Request) {
	return func(r *http.Request) {
		r.Body = io.NopCloser(strings.NewReader(body))
		r.ContentLength = int64(len(body))
		r.Header.Set("Content-Type", "application/json")
	}
}

func jsonBody(t *testing.T, body any) func(*http.Request) {
	t.Helper()
	text, err := json.Marshal(body)
	must(t, err)
	return withBody(string(text))
}

// call checks the status and decodes the answer.
func call[T any](c *client, status int, method, path string, body any) (out T) {
	c.t.Helper()
	var edit []func(*http.Request)
	if body != nil {
		edit = append(edit, jsonBody(c.t, body))
	}
	res := c.do(method, path, edit...)
	text, err := io.ReadAll(res.Body)
	must(c.t, err)
	if res.StatusCode != status {
		c.t.Fatalf("%s %s: got %d, want %d: %s", method, path, res.StatusCode, status, text)
	}
	decoder := json.NewDecoder(bytes.NewReader(text))
	decoder.DisallowUnknownFields()
	must(c.t, decoder.Decode(&out))
	return out
}

// twoUsers returns clients of the same app, signed in as different people.
func twoUsers(t *testing.T) (ana, bia *client, db database) {
	t.Helper()
	all, db := users(t, "ana", "bia")
	return all[0], all[1], db
}

func users(t *testing.T, names ...string) (all []*client, db database) {
	t.Helper()
	db = migratedDatabase(t)
	s := open(t, db.app)
	return signUp(t, s, server.New(s, server.Options{}), names...), db
}

func signUp(t *testing.T, s *store.Store, h http.Handler, names ...string) (all []*client) {
	t.Helper()
	for _, name := range names {
		token, err := s.SignIn(t.Context(), "test", name, name, store.Login{})
		must(t, err)
		all = append(all, &client{t: t, h: h, cookie: &http.Cookie{Name: "session", Value: token}})
	}
	return all
}

func (c *client) account(kind, name string) store.Account {
	c.t.Helper()
	return call[store.Account](c, http.StatusCreated, "POST", "/api/accounts", fields{"kind": kind, "name": name})
}

func (c *client) transactions(from, to string) []store.Transaction {
	c.t.Helper()
	return call[[]store.Transaction](c, http.StatusOK, "GET", "/api/transactions?from="+from+"&to="+to, nil)
}

func purchase(account uuid.UUID, date string, cents int64, description string) fields {
	return fields{"id": uuid.New(), "account_id": account, "date": date, "amount_cents": cents, "description": description}
}

func without(f fields, key string) fields {
	f = maps.Clone(f)
	delete(f, key)
	return f
}

func with(f fields, key string, value any) fields {
	f = maps.Clone(f)
	f[key] = value
	return f
}

func TestAccounts(t *testing.T) {
	t.Parallel()
	c, _, _ := twoUsers(t)
	if all := call[[]store.Account](c, http.StatusOK, "GET", "/api/accounts", nil); len(all) != 0 {
		t.Errorf("a new user has accounts: %v", all)
	}
	card, bank := c.account("credit_card", "  Cartão  "), c.account("checking", "Conta")
	if card.Name != "Cartão" || card.Kind != "credit_card" {
		t.Errorf("created %+v", card)
	}
	c.want(http.StatusConflict, "POST", "/api/accounts", jsonBody(t, fields{"kind": "checking", "name": "CARTÃO"}))
	c.want(http.StatusConflict, "PUT", "/api/accounts/"+bank.ID.String(), jsonBody(t, fields{"name": "cartão"}))

	bank = call[store.Account](c, http.StatusOK, "PUT", "/api/accounts/"+bank.ID.String(), fields{"name": "Banco"})
	if all := call[[]store.Account](c, http.StatusOK, "GET", "/api/accounts", nil); !slices.Equal(all, []store.Account{card, bank}) {
		t.Errorf("listed %v", all)
	}

	bought := purchase(card.ID, "2026-12-01", -100, "Padaria")
	c.want(http.StatusCreated, "POST", "/api/transactions", jsonBody(t, bought))
	c.want(http.StatusConflict, "DELETE", "/api/accounts/"+card.ID.String())
	c.want(http.StatusNoContent, "DELETE", "/api/transactions/"+bought["id"].(uuid.UUID).String())
	c.want(http.StatusNoContent, "DELETE", "/api/accounts/"+card.ID.String())
	c.want(http.StatusNotFound, "DELETE", "/api/accounts/"+card.ID.String())
}

func TestCategories(t *testing.T) {
	t.Parallel()
	c, _, _ := twoUsers(t)
	names := func() (names []string) {
		for _, category := range call[[]store.Category](c, http.StatusOK, "GET", "/api/categories", nil) {
			names = append(names, category.Name)
		}
		return names
	}
	if got := names(); len(got) != 10 {
		t.Errorf("a new user starts with %v", got)
	}
	for _, category := range call[[]store.Category](c, http.StatusOK, "GET", "/api/categories", nil) {
		if category.Icon == "tag" {
			t.Errorf("%s starts without an icon of its own", category.Name)
		}
	}
	water := call[store.Category](c, http.StatusCreated, "POST", "/api/categories", fields{"name": "Água"})
	if water.Icon != "tag" {
		t.Errorf("a new category has the icon %q", water.Icon)
	}
	if got := names(); got[0] != "Água" || got[1] != "Assinaturas" {
		t.Errorf("not in alphabetical order: %v", got)
	}
	c.want(http.StatusConflict, "POST", "/api/categories", jsonBody(t, fields{"name": "SAÚDE"}))
	c.want(http.StatusConflict, "POST", "/api/categories", jsonBody(t, fields{"name": "Sau\u0301de"})) // decomposed accent
	c.want(http.StatusConflict, "PUT", "/api/categories/"+water.ID.String(), jsonBody(t, fields{"name": "saúde"}))
	chosen := call[store.Category](c, http.StatusOK, "PUT", "/api/categories/"+water.ID.String(), fields{"name": "Água", "icon": "bolt"})
	renamed := call[store.Category](c, http.StatusOK, "PUT", "/api/categories/"+water.ID.String(), fields{"name": "água"}) // an old version of the app
	if chosen.Icon != "bolt" || renamed.Icon != "bolt" || renamed.Name != "água" {
		t.Errorf("changed to %+v and then %+v", chosen, renamed)
	}
	c.want(http.StatusUnprocessableEntity, "PUT", "/api/categories/"+water.ID.String(), jsonBody(t, fields{"name": "água", "icon": "💧"}))
	spec, err := loadContract()
	must(t, err)
	for _, icon := range spec.doc.Components.Schemas["CategoryIcon"].Value.Enum {
		c.want(http.StatusOK, "PUT", "/api/categories/"+water.ID.String(), jsonBody(t, fields{"name": "água", "icon": icon}))
	}

	bill := with(purchase(c.account("checking", "Conta").ID, "2026-12-01", -9000, "Conta de água"), "category_id", water.ID)
	if got := call[store.Transaction](c, http.StatusCreated, "POST", "/api/transactions", bill); got.CategoryID == nil || *got.CategoryID != water.ID {
		t.Errorf("recorded %+v", got)
	}
	c.want(http.StatusNoContent, "DELETE", "/api/categories/"+water.ID.String())
	if got := c.transactions("2026-12-01", "2026-12-01"); len(got) != 1 || got[0].CategoryID != nil {
		t.Errorf("after deleting the category: %+v", got)
	}
}

func TestTransactions(t *testing.T) {
	t.Parallel()
	c, _, _ := twoUsers(t)
	card, bank := c.account("credit_card", "Cartão"), c.account("checking", "Conta")
	first := purchase(card.ID, "2026-12-01", -4590, "Mercado")
	for _, f := range []fields{
		first,
		purchase(bank.ID, "2026-12-31", 500000, "Salário"),
		purchase(card.ID, "2026-12-01", -1200, "Café"),
		purchase(card.ID, "2026-11-30", -1, "Antes"),
		purchase(card.ID, "2027-01-01", -1, "Depois"),
	} {
		c.want(http.StatusCreated, "POST", "/api/transactions", jsonBody(t, f))
	}
	descriptions := func() (all []string) {
		for _, got := range c.transactions("2026-12-01", "2026-12-31") {
			all = append(all, got.Description)
		}
		return all
	}
	if got := descriptions(); !slices.Equal(got, []string{"Salário", "Café", "Mercado"}) {
		t.Errorf("listed %v", got)
	}

	path := "/api/transactions/" + first["id"].(uuid.UUID).String()
	edited := without(with(with(first, "amount_cents", -5000), "account_id", bank.ID), "id")
	want := call[store.Transaction](c, http.StatusOK, "PUT", path, edited)
	if want.AmountCents != -5000 || want.AccountID != bank.ID || want.Date.String() != "2026-12-01" {
		t.Errorf("edited to %+v", want)
	}

	// The phone did not get the first answer and sends the purchase again, after the edit.
	if got := call[store.Transaction](c, http.StatusOK, "POST", "/api/transactions", first); !reflect.DeepEqual(got, want) {
		t.Errorf("sending again changed it to %+v", got)
	}
	if got := descriptions(); len(got) != 3 {
		t.Errorf("sending again duplicated: %v", got)
	}

	c.want(http.StatusNoContent, "DELETE", path)
	c.want(http.StatusNotFound, "DELETE", path)
	c.want(http.StatusNotFound, "PUT", path, jsonBody(t, edited))
	if got := descriptions(); len(got) != 2 {
		t.Errorf("after deleting: %v", got)
	}
}

func TestInvalidRequests(t *testing.T) {
	t.Parallel()
	c, _, _ := twoUsers(t)
	valid := purchase(c.account("credit_card", "Cartão").ID, "2026-12-01", -100, "Padaria")
	const post, path = "POST", "/api/transactions"

	for field, bodies := range map[string][]fields{
		"id":           {without(valid, "id")},
		"account_id":   {without(valid, "account_id"), with(valid, "account_id", uuid.New())},
		"category_id":  {with(valid, "category_id", uuid.New())},
		"date":         {without(valid, "date"), with(valid, "date", "0206-12-01"), with(valid, "date", "2100-01-01")},
		"amount_cents": {without(valid, "amount_cents"), with(valid, "amount_cents", 100_000_000_001), with(valid, "amount_cents", -100_000_000_001)},
		"description": {without(valid, "description"), with(valid, "description", " \t "),
			with(valid, "description", strings.Repeat("é", 201)), with(valid, "description", "a\x00b")},
	} {
		for _, body := range bodies {
			got := call[struct {
				Title, Detail string
				Status        int
				Fields        map[string]string
			}](c, http.StatusUnprocessableEntity, post, path, body)
			if got.Fields[field] == "" || len(got.Fields) != 1 {
				t.Errorf("%v: want a problem only in %s, got %v", body, field, got.Fields)
			}
		}
	}
	c.want(http.StatusCreated, post, path, jsonBody(t, with(valid, "description", strings.Repeat("é", 200))))

	for name, body := range map[string]string{
		"empty": ``, "not JSON": `{`, "two values": `{} {}`, "unknown field": `{"amount": 1}`,
		"decimal amount": `{"amount_cents": 1.5}`, "impossible date": `{"date": "2026-02-30"}`,
		"date with time": `{"date": "2026-02-20T00:00:00Z"}`, "ID that is not a UUID": `{"id": "1"}`,
	} {
		if res := c.do(post, path, withBody(body)); res.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: got %d", name, res.StatusCode)
		}
	}
	c.want(http.StatusRequestEntityTooLarge, post, path, withBody(`{"description": "`+strings.Repeat("a", 1<<20)+`"}`))
	c.want(http.StatusUnsupportedMediaType, post, path, jsonBody(t, valid), func(r *http.Request) {
		r.Header.Set("Content-Type", "text/plain")
	})

	c.want(http.StatusUnprocessableEntity, post, "/api/accounts", jsonBody(t, fields{"kind": "savings", "name": "x"}))
	c.want(http.StatusUnprocessableEntity, post, "/api/categories", jsonBody(t, fields{"name": strings.Repeat("a", 61)}))
	c.want(http.StatusNotFound, "DELETE", "/api/categories/1")

	for query, status := range map[string]int{
		"":                               http.StatusUnprocessableEntity,
		"?from=2026-01-01":               http.StatusUnprocessableEntity,
		"?from=2026-01-02&to=2026-01-01": http.StatusUnprocessableEntity,
		"?from=2026-01-01&to=2027-01-02": http.StatusOK,
		"?from=2026-01-01&to=2027-01-03": http.StatusUnprocessableEntity,
	} {
		c.want(status, "GET", path+query)
	}
}

func TestUsersCannotReachEachOther(t *testing.T) {
	t.Parallel()
	for name, onlyTheCode := range map[string]bool{"both barriers": false, "only the filter in the code": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			usersCannotReachEachOther(t, onlyTheCode)
		})
	}
}

func usersCannotReachEachOther(t *testing.T, onlyTheCode bool) {
	ana, bia, db := twoUsers(t)
	if onlyTheCode {
		exec(t, connect(t, db.owner), `
			ALTER TABLE accounts DISABLE ROW LEVEL SECURITY;
			ALTER TABLE categories DISABLE ROW LEVEL SECURITY;
			ALTER TABLE transactions DISABLE ROW LEVEL SECURITY`)
	}
	account := ana.account("credit_card", "Cartão")
	category := call[[]store.Category](ana, http.StatusOK, "GET", "/api/categories", nil)[0]
	bought := with(purchase(account.ID, "2026-12-01", -100, "Padaria"), "category_id", category.ID)
	want := call[store.Transaction](ana, http.StatusCreated, "POST", "/api/transactions", bought)

	// Bia knows every ID, and owns an account with the same name.
	own := bia.account("credit_card", "Cartão")
	if got := bia.transactions("2026-12-01", "2026-12-31"); len(got) != 0 {
		t.Errorf("Bia sees %v", got)
	}
	rename, edited := jsonBody(t, fields{"name": "Bia"}), without(without(with(bought, "account_id", own.ID), "category_id"), "id")
	for _, path := range []string{"/api/accounts/" + account.ID.String(), "/api/categories/" + category.ID.String()} {
		bia.want(http.StatusNotFound, "PUT", path, rename)
		bia.want(http.StatusNotFound, "DELETE", path)
	}
	path := "/api/transactions/" + want.ID.String()
	bia.want(http.StatusNotFound, "PUT", path, jsonBody(t, edited))
	bia.want(http.StatusNotFound, "DELETE", path)

	bia.want(http.StatusUnprocessableEntity, "POST", "/api/transactions",
		jsonBody(t, purchase(account.ID, "2026-12-01", -1, "Na conta da Ana")))
	bia.want(http.StatusUnprocessableEntity, "POST", "/api/transactions",
		jsonBody(t, with(purchase(own.ID, "2026-12-01", -1, "Na categoria da Ana"), "category_id", category.ID)))

	// Even the same ID is another transaction, and does not reveal that Ana has it.
	bia.want(http.StatusGone, "POST", "/api/transactions", jsonBody(t, with(edited, "id", want.ID))) // she tried to delete it above
	bia.want(http.StatusCreated, "POST", "/api/transactions?restore=true", jsonBody(t, with(edited, "id", want.ID)))
	if got := ana.transactions("2026-12-01", "2026-12-31"); len(got) != 1 || got[0].AccountID != account.ID || got[0].Description != want.Description {
		t.Errorf("Ana now has %+v", got)
	}

	for _, path := range []string{"/api/accounts", "/api/categories"} {
		for _, row := range call[[]fields](bia, http.StatusOK, "GET", path, nil) {
			if row["id"] == account.ID.String() || row["id"] == category.ID.String() {
				t.Errorf("GET %s shows a row of Ana to Bia", path)
			}
		}
	}
	if onlyTheCode {
		return
	}

	// Without the filter in the code, the database still separates them.
	conn := connect(t, db.app)
	for _, table := range []string{"accounts", "categories", "transactions"} {
		seesOnlyOwnRows(t, conn, ana.user().ID, table, "user_id")
	}
}
