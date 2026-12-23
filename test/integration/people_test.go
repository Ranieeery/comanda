package integration

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"
	"uuid"

	"github.com/Ranieeery/comanda/internal/store"
)

func (c *client) person(name string) store.Person {
	c.t.Helper()
	return call[store.Person](c, http.StatusCreated, "POST", "/api/people?today=2026-12-23", fields{"name": name})
}

func (c *client) tab(p store.Person, today string) store.Tab {
	c.t.Helper()
	return call[store.Tab](c, http.StatusOK, "GET", "/api/people/"+p.ID.String()+"?today="+today, nil)
}

func (c *client) post(path string, body fields) fields {
	c.t.Helper()
	c.want(http.StatusCreated, "POST", path, jsonBody(c.t, body))
	return body
}

func share(p store.Person, cents int) fields { return fields{"person_id": p.ID, "amount_cents": cents} }

func TestTabs(t *testing.T) {
	t.Parallel()
	c, _, _ := twoUsers(t)
	card, bank := c.card(1, 500000), c.account("checking", "Conta")
	c.put(noContent, "/api/cycles/2027-01/plan", fields{"income_cents": 100000, "save_cents": 0})
	ana, leo := c.person("Ana"), c.person("Léo")
	if ana.Color != 0 || leo.Color != 1 || ana.OwedCents != 0 || ana.Closed {
		t.Errorf("new tabs: %+v, %+v", ana, leo)
	}

	dinner := c.post("/api/transactions", with(purchase(card.ID, "2026-12-10", -10000, "Jantar"), "shares", []fields{share(ana, 3000), share(leo, 3000)}))
	c.post("/api/transactions", with(purchase(card.ID, "2026-11-20", -2000, "Pizza"), "shares", []fields{share(ana, 2000)}))
	c.post("/api/transactions", with(with(purchase(card.ID, "2026-12-12", 1000, "Estorno"), "kind", "refund"), "shares", []fields{share(ana, 500)}))
	c.post("/api/plans", fields{"id": uuid.New(), "account_id": card.ID, "date": "2026-12-01", "total_cents": -10000, "description": "Fone", "count": 3,
		"shares": []fields{share(ana, 5000)}})
	pay := c.post("/api/transactions", with(with(purchase(bank.ID, "2026-12-15", 1500, "Pix da Ana"), "kind", "repayment"), "person_id", ana.ID))

	got := c.tab(ana, "2026-12-23")
	// 30 + 20 - 5 + 16.67 - 15, and 5 of the 20 from the invoice of December are late.
	if p := got.Person; p.OwedCents != 4667 || p.LateCents != 0 || len(p.Next) != 2 || p.Next[0].AmountCents != 1666 || p.Next[0].Cycle.String() != "2027-02" {
		t.Errorf("Ana: %+v", p)
	}
	if len(got.Items) != 5 || got.Items[0].AmountCents != -1500 || !got.Items[0].Payment || got.Items[3].Installment == nil {
		t.Errorf("items: %+v", got.Items)
	}
	c.want(noContent, "DELETE", "/api/transactions/"+pay["id"].(uuid.UUID).String())
	if p := c.tab(ana, "2026-12-23").Person; p.OwedCents != 6167 || p.LateCents != 1500 || p.LateSince.String() != "2026-12-01" {
		t.Errorf("without the payment: %+v", p)
	}
	c.post("/api/transactions?restore=true", pay)

	// Only the part of the user counts, and the whole purchase is in the invoice.
	cycle := c.cycle("today=2026-12-23")
	if cycle.Totals.Occasional != 4000-500 || cycle.Totals.Installments != 3334-1667 || cycle.Totals.Received != 0 || cycle.Cards[0].InvoiceCents != 10000-1000+3334 {
		t.Errorf("cycle: %+v, invoice %d", cycle.Totals, cycle.Cards[0].InvoiceCents)
	}

	// An instalment that changes hands takes the next ones along.
	plan := call[[]store.Plan](c, http.StatusOK, "GET", "/api/plans?from=2026-11-24", nil)[0]
	if plan.Installments[2].SharedCents != 1666 {
		t.Errorf("plan: %+v", plan)
	}
	c.put(http.StatusOK, "/api/transactions/"+plan.Installments[0].TransactionID.String(),
		with(without(purchase(card.ID, "2026-12-01", -3334, "Fone"), "id"), "shares", []fields{share(leo, 3334)}))
	plan = call[[]store.Plan](c, http.StatusOK, "GET", "/api/plans?from=2026-11-24", nil)[0]
	if p := c.tab(leo, "2026-12-23").Person; plan.Installments[1].SharedCents != 3333 || p.OwedCents != 3000+3334 || len(p.Next) != 2 || len(c.tab(ana, "2026-12-23").Person.Next) != 0 {
		t.Errorf("after moving: %+v, %+v", plan, p)
	}

	// A tab closes when nothing is owed, and opens again with a new entry.
	path := "/api/people/" + ana.ID.String() + "?today=2026-12-23"
	c.put(http.StatusConflict, path, fields{"name": "Ana", "closed": true})
	c.want(http.StatusConflict, "DELETE", "/api/people/"+ana.ID.String())
	c.post("/api/transactions", with(with(purchase(bank.ID, "2026-12-20", 3000, "Pix"), "kind", "repayment"), "person_id", ana.ID))
	c.put(http.StatusOK, path, fields{"name": "Ana Maria", "closed": true})
	if p := c.tab(ana, "2026-12-23").Person; !p.Closed || p.Name != "Ana Maria" || p.OwedCents != 0 {
		t.Errorf("closed: %+v", p)
	}
	c.put(http.StatusOK, "/api/transactions/"+dinner["id"].(uuid.UUID).String(), without(with(dinner, "shares", []fields{share(ana, 9000)}), "id"))
	if p := c.tab(ana, "2026-12-23").Person; p.Closed || p.OwedCents != 6000 {
		t.Errorf("opened again: %+v", p)
	}
	if p := c.tab(leo, "2026-12-23").Person; p.OwedCents != 3334 {
		t.Errorf("Léo left the dinner: %+v", p)
	}
	nobody := c.person("Ninguém")
	c.want(noContent, "DELETE", "/api/people/"+nobody.ID.String())
	if all := call[[]store.Person](c, http.StatusOK, "GET", "/api/people?today=2026-12-23", nil); len(all) != 2 {
		t.Errorf("people: %+v", all)
	}
}

func TestInvalidPeople(t *testing.T) {
	t.Parallel()
	c, _, _ := twoUsers(t)
	card := c.card(1, nil)
	ana, leo := c.person("Ana"), c.person("Léo")
	c.want(http.StatusConflict, "POST", "/api/people?today=2026-12-23", jsonBody(t, fields{"name": "ANA"}))
	c.want(http.StatusUnprocessableEntity, "POST", "/api/people?today=2026-12-23", jsonBody(t, fields{"name": " "}))
	c.want(http.StatusUnprocessableEntity, "GET", "/api/people")
	c.want(http.StatusNotFound, "GET", "/api/people/"+uuid.New().String()+"?today=2026-12-23")
	c.put(http.StatusNotFound, "/api/people/"+uuid.New().String()+"?today=2026-12-23", fields{"name": "X", "closed": false})

	valid := purchase(card.ID, "2026-12-10", -1000, "Loja")
	for name, body := range map[string]fields{
		"more than the amount":  with(valid, "shares", []fields{share(ana, 600), share(leo, 500)}),
		"the same person twice": with(valid, "shares", []fields{share(ana, 100), share(ana, 100)}),
		"nothing":               with(valid, "shares", []fields{share(ana, 0)}),
		"nobody":                with(valid, "shares", []fields{{"person_id": uuid.New(), "amount_cents": 1}}),
		"a transfer":            with(with(valid, "kind", "transfer"), "shares", []fields{share(ana, 100)}),
		"a repayment from none": with(with(valid, "kind", "repayment"), "amount_cents", 100),
		"a repayment going out": with(with(valid, "kind", "repayment"), "person_id", ana.ID),
		"a repayment of nobody": with(with(with(valid, "kind", "repayment"), "amount_cents", 100), "person_id", uuid.New()),
	} {
		res := c.do("POST", "/api/transactions", jsonBody(t, body))
		if res.StatusCode != http.StatusUnprocessableEntity {
			t.Errorf("%s: got %d", name, res.StatusCode)
		}
	}
	c.want(http.StatusUnprocessableEntity, "POST", "/api/plans", jsonBody(t, fields{"id": uuid.New(), "account_id": card.ID, "date": "2026-12-01",
		"total_cents": -100, "description": "Fone", "count": 2, "shares": []fields{share(ana, 101)}}))
}

// The bank confirms what was written by hand, and whose it is stays.
func TestImportKeepsTheTabs(t *testing.T) {
	t.Parallel()
	c, _, db := twoUsers(t)
	card, bank := c.card(1, nil), c.account("checking", "Conta")
	ana := c.person("Ana")
	coffee := c.post("/api/transactions", with(purchase(card.ID, "2026-12-15", -3000, "Café e prosa"), "shares", []fields{share(ana, 1500)}))
	before := everything(t, db)

	review := c.review(statementFile(t, "card.ofx"), "")
	confirm := review.confirm()
	for _, item := range confirm["items"].([]fields) {
		if item["installment"] != nil && item["description"] == "Loja Exemplo" {
			item["shares"] = []fields{share(ana, 9999)}
		}
	}
	c.want(http.StatusCreated, "POST", "/api/imports", jsonBody(t, confirm))
	// The real price was 35, so half of it is 17.50. The other instalments follow the first.
	p := c.tab(ana, "2026-12-23").Person
	if p.OwedCents != 1750+9999 || len(p.Next) != 2 || p.Next[1].AmountCents != 9999 {
		t.Errorf("after the import: %+v", p)
	}
	c.want(noContent, "DELETE", "/api/imports/"+confirm["id"].(uuid.UUID).String())
	if after := everything(t, db); after != before {
		t.Errorf("undo changed %s\ninto %s", before, after)
	}
	if p := c.tab(ana, "2026-12-23").Person; p.OwedCents != 1500 {
		t.Errorf("after the undo: %+v", p)
	}

	// Someone who paid the invoice stays as the one who paid it, though the bank only sees a payment.
	var paid fields
	for _, item := range c.review(statementFile(t, "card.ofx"), "").Items {
		if item["kind"] == "transfer" {
			paid = item
		}
	}
	onCard := c.post("/api/transactions", with(with(purchase(card.ID, paid["date"].(string), int64(paid["amount_cents"].(float64)), "Ana pagou a fatura"), "kind", "repayment"), "person_id", ana.ID))
	match, _ := c.review(statementFile(t, "card.ofx"), "").item(t, paid["description"].(string))["match"].(map[string]any)
	if match["kind"] != "repayment" || match["person_id"] != ana.ID.String() {
		t.Errorf("the payment of the invoice matches %v", match)
	}
	c.want(noContent, "DELETE", "/api/transactions/"+onCard["id"].(uuid.UUID).String())

	// The next file proposes who was last chosen for each store.
	c.want(noContent, "DELETE", "/api/transactions/"+coffee["id"].(uuid.UUID).String())
	c.post("/api/transactions", with(purchase(card.ID, "2026-11-01", -100, "Padaria Exemplo"), "shares", []fields{share(ana, 50)}))
	if got := c.review(statementFile(t, "card.ofx"), "").item(t, "Padaria Exemplo"); got["person_id"] != ana.ID.String() {
		t.Errorf("suggested for the bakery: %v", got["person_id"])
	}
	if got := call[fields](c, http.StatusOK, "GET", "/api/suggestion?description=padaria+exemplo&date=2026-12-23", nil); got["person_id"] != ana.ID.String() {
		t.Errorf("suggested while typing: %v", got["person_id"])
	}

	// A repayment written by hand meets the one of the bank.
	var pix fields
	for _, item := range c.review(statementFile(t, "checking.ofx"), "").Items {
		if item["kind"] == "income" {
			pix = item
			break
		}
	}
	c.post("/api/transactions", with(with(purchase(bank.ID, pix["date"].(string), int64(pix["amount_cents"].(float64)), "Ana pagou"), "kind", "repayment"), "person_id", ana.ID))
	review = c.review(statementFile(t, "checking.ofx"), "")
	c.want(http.StatusCreated, "POST", "/api/imports", jsonBody(t, review.confirm()))
	payments := 0
	for _, item := range c.tab(ana, "2026-12-23").Items {
		if item.Payment {
			payments++
		}
	}
	if payments != 1 {
		t.Errorf("%d payments", payments)
	}
}

func TestChangingHandsInTheReview(t *testing.T) {
	t.Parallel()
	c, _, db := twoUsers(t)
	card := c.card(1, nil)
	ana := c.person("Ana")
	c.post("/api/plans", fields{"id": uuid.New(), "account_id": card.ID, "date": "2026-11-26", "total_cents": -29997, "description": "Loja Exemplo", "count": 3})
	before := everything(t, db)
	review := c.review(statementFile(t, "card.ofx"), "")
	confirm := review.confirm()
	for _, item := range confirm["items"].([]fields) {
		if item["installment"] != nil && item["description"] == "Loja Exemplo" {
			if item["action"] != "link" {
				t.Fatalf("not linked: %v", item)
			}
			item["shares"] = []fields{share(ana, 9999)}
		}
	}
	c.want(http.StatusCreated, "POST", "/api/imports", jsonBody(t, confirm))
	if p := c.tab(ana, "2026-12-23").Person; p.OwedCents != 9999 || len(p.Next) != 2 {
		t.Errorf("the instalments to come stayed: %+v", p)
	}
	c.want(noContent, "DELETE", "/api/imports/"+confirm["id"].(uuid.UUID).String())
	if after := everything(t, db); after != before {
		t.Errorf("undo changed %s\ninto %s", before, after)
	}
}

func TestClosedTabs(t *testing.T) {
	t.Parallel()
	c, _, _ := twoUsers(t)
	card, bank := c.card(1, nil), c.account("checking", "Conta")
	ana := c.person("Ana")
	path := "/api/people/" + ana.ID.String() + "?today=2026-12-23"
	c.post("/api/plans", fields{"id": uuid.New(), "account_id": card.ID, "date": "2026-12-01", "total_cents": -30000, "description": "Fone", "count": 3,
		"shares": []fields{share(ana, 30000)}})
	pay := c.post("/api/transactions", with(with(purchase(bank.ID, "2026-12-20", 30000, "Pix"), "kind", "repayment"), "person_id", ana.ID))
	c.put(http.StatusOK, path, fields{"name": "Ana", "closed": true}) // everything was paid in advance
	if p := c.tab(ana, "2026-12-23").Person; !p.Closed || p.OwedCents != -20000 {
		t.Errorf("paid in advance: %+v", p)
	}
	c.want(noContent, "DELETE", "/api/transactions/"+pay["id"].(uuid.UUID).String())
	if p := c.tab(ana, "2026-12-23").Person; p.Closed || p.OwedCents != 10000 {
		t.Errorf("without the payment: %+v", p)
	}

	// An older version of the app does not know the shares, and must not remove them.
	first := call[[]store.Plan](c, http.StatusOK, "GET", "/api/plans?from=2026-11-24", nil)[0].Installments[0]
	c.put(http.StatusOK, "/api/transactions/"+first.TransactionID.String(), without(purchase(card.ID, "2026-12-01", -8000, "Fone"), "id"))
	if p := c.tab(ana, "2026-12-23").Person; p.OwedCents != 8000 || len(p.Next) != 2 {
		t.Errorf("edited without shares: %+v", p)
	}
}

func TestPeopleAreIsolated(t *testing.T) {
	t.Parallel()
	for name, onlyTheCode := range map[string]bool{"both barriers": false, "only the filter in the code": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ana, bia, db := twoUsers(t)
			if onlyTheCode {
				conn := connect(t, db.owner)
				for _, table := range []string{"people", "shares", "accounts", "categories", "transactions", "plans", "imports", "import_entries", "closings"} {
					exec(t, conn, "ALTER TABLE "+table+" DISABLE ROW LEVEL SECURITY")
				}
			}
			card, leo := ana.card(1, nil), ana.person("Léo")
			ana.post("/api/transactions", with(purchase(card.ID, "2026-12-10", -1000, "Loja"), "shares", []fields{share(leo, 400)}))
			before, _ := json.Marshal(ana.tab(leo, "2026-12-23"))

			own := bia.account("checking", "Conta")
			path := "/api/people/" + leo.ID.String()
			bia.want(http.StatusNotFound, "GET", path+"?today=2026-12-23")
			bia.put(http.StatusNotFound, path+"?today=2026-12-23", fields{"name": "Bia", "closed": false})
			bia.want(http.StatusNotFound, "DELETE", path)
			bia.want(http.StatusUnprocessableEntity, "POST", "/api/transactions",
				jsonBody(t, with(purchase(own.ID, "2026-12-10", -1000, "Loja"), "shares", []fields{share(leo, 1)})))
			bia.want(http.StatusUnprocessableEntity, "POST", "/api/transactions",
				jsonBody(t, with(with(purchase(own.ID, "2026-12-10", 1000, "Loja"), "kind", "repayment"), "person_id", leo.ID)))
			if all := call[[]store.Person](bia, http.StatusOK, "GET", "/api/people?today=2026-12-23", nil); len(all) != 0 {
				t.Errorf("Bia sees %+v", all)
			}
			if got := call[fields](bia, http.StatusOK, "GET", "/api/suggestion?description=loja&date=2026-12-23", nil); got["person_id"] != nil {
				t.Errorf("Bia is offered %v", got)
			}
			if after, _ := json.Marshal(ana.tab(leo, "2026-12-23")); !slices.Equal(after, before) {
				t.Errorf("Bia changed the tab\nbefore %s\nafter  %s", before, after)
			}
			if !onlyTheCode {
				for _, table := range []string{"people", "shares"} {
					seesOnlyOwnRows(t, connect(t, db.app), ana.user().ID, table, "user_id")
				}
			}
		})
	}
}
