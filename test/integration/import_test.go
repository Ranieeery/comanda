package integration

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Ranieeery/comanda/internal/budget"
	"github.com/Ranieeery/comanda/internal/date"
	"github.com/Ranieeery/comanda/internal/statement"
	"github.com/Ranieeery/comanda/internal/store"
)

type reviewed struct {
	AccountKind string          `json:"account_kind"`
	AccountID   *uuid.UUID      `json:"account_id"`
	From        string          `json:"from"`
	To          string          `json:"to"`
	Known       int             `json:"known"`
	Opening     *int64          `json:"opening_cents"`
	Forecast    *store.Forecast `json:"forecast"`
	Items       []fields        `json:"items"`
}

func statementFile(t *testing.T, name string) string {
	t.Helper()
	file, err := os.ReadFile("../../internal/statement/testdata/" + name)
	must(t, err)
	return string(file)
}

func ofx(file string) func(*http.Request) {
	return func(r *http.Request) {
		withBody(file)(r)
		r.Header.Set("Content-Type", "application/x-ofx")
	}
}

func (c *client) review(file, query string) (out reviewed) {
	c.t.Helper()
	res := c.do("POST", "/api/imports/review"+query, ofx(file))
	if res.StatusCode != http.StatusOK {
		c.t.Fatalf("review: %d", res.StatusCode)
	}
	must(c.t, json.NewDecoder(res.Body).Decode(&out))
	return out
}

// confirm accepts the review as it is: links what matches and creates the rest.
func (r reviewed) confirm() fields {
	items := []fields{}
	for _, item := range r.Items {
		chosen := without(with(item, "action", "create"), "match")
		if match, ok := item["match"].(map[string]any); ok {
			chosen["action"], chosen["transaction_id"] = "link", match["transaction_id"]
			chosen["kind"], chosen["category_id"] = match["kind"], match["category_id"]
			chosen["fixed_id"], chosen["person_id"], chosen["shares"] = match["fixed_id"], match["person_id"], match["shares"]
		}
		items = append(items, chosen)
	}
	return fields{"id": uuid.New(), "account_id": r.AccountID, "from": r.From, "to": r.To, "opening_cents": r.Opening, "items": items}
}

func (r reviewed) item(t *testing.T, description string) fields {
	t.Helper()
	for _, item := range r.Items {
		if item["description"] == description {
			return item
		}
	}
	t.Fatalf("no %q in the review", description)
	return nil
}

func (c *client) importFile(file string) (id string) {
	c.t.Helper()
	body := c.review(file, "").confirm()
	c.want(http.StatusCreated, "POST", "/api/imports", jsonBody(c.t, body))
	return body["id"].(uuid.UUID).String()
}

// everything is all that the user has, to compare before and after.
func everything(t *testing.T, db database) string {
	t.Helper()
	var all string
	must(t, connect(t, db.admin).QueryRow(t.Context(), `
		SELECT jsonb_build_object(
			'transactions', (SELECT jsonb_agg(to_jsonb(t) - 'updated_at' ORDER BY t.user_id, t.id) FROM transactions t),
			'shares', (SELECT jsonb_agg(to_jsonb(s) ORDER BY s.user_id, s.transaction_id, s.person_id) FROM shares s),
			'plans', (SELECT jsonb_agg(to_jsonb(p) ORDER BY p.user_id, p.id) FROM plans p),
			'imports', (SELECT jsonb_agg(to_jsonb(i) ORDER BY i.user_id, i.id) FROM imports i),
			'entries', (SELECT jsonb_agg(to_jsonb(e) ORDER BY e.user_id, e.key) FROM import_entries e))::text`).Scan(&all))
	return all
}

// openInvoice writes the file of an invoice that opened on the last day 10, whatever today is.
func openInvoice(balance string, entries ...string) (file string, opened date.Date) {
	today, _ := date.Parse(time.Now().Format(time.DateOnly))
	opened = today.Month().Day(10)
	if today.Before(opened) {
		opened = opened.AddMonths(-1)
	}
	return invoiceFile(opened, balance, entries...), opened
}

func invoiceFile(opened date.Date, balance string, entries ...string) string {
	stamp := func(d date.Date) string { return strings.ReplaceAll(d.String(), "-", "") }
	var list strings.Builder
	for i, entry := range entries {
		after, rest, _ := strings.Cut(entry, " ")
		cents, memo, _ := strings.Cut(rest, " ")
		days, _ := strconv.Atoi(after)
		fmt.Fprintf(&list, "<STMTTRN><DTPOSTED>%s<TRNAMT>%s<FITID>o-%d<MEMO>%s</STMTTRN>\n", stamp(opened.AddDays(days)), cents, i, memo)
	}
	return fmt.Sprintf("<OFX><CCSTMTRS><CURDEF>BRL<BANKTRANLIST><DTSTART>%s<DTEND>%s\n%s</BANKTRANLIST><LEDGERBAL><BALAMT>%s<DTASOF>%s</LEDGERBAL></CCSTMTRS></OFX>",
		stamp(opened), stamp(opened.AddMonths(1)), list.String(), balance, stamp(opened.AddMonths(1)))
}

// The bank asked 4.500,01 before, took a refund from it, and one cent was left to pay.
func TestInvoiceAsTheBankCountsIt(t *testing.T) {
	t.Parallel()
	c, _, _ := twoUsers(t)
	card := c.account("credit_card", "Cartão")
	file, opened := openInvoice("-770.01", "-1 140.00 Estorno de Loja", "2 4360.00 Pagamento recebido", "3 -1000.00 Mercado", "4 30.00 Estorno de Mercado", "14 200.00 Pagamento recebido")
	// Close to the end of the invoice, when all of that already happened.
	day := opened.AddDays(20).String()
	invoice := func() (store.Cycle, budget.Bill) {
		t.Helper()
		cycle := c.cycle("today=" + day)
		if len(cycle.Cards) != 1 || len(cycle.Invoices) != 1 || cycle.Cards[0].InvoiceCents != cycle.Invoices[0].Cents || cycle.Invoices[0].AccountID != card.ID {
			t.Fatalf("cards %+v, invoices %+v", cycle.Cards, cycle.Invoices)
		}
		return cycle, cycle.Invoices[0]
	}

	// As the ones imported before the app kept the balance.
	first := c.review(file, "")
	if first.Opening == nil || *first.Opening != 450001 {
		t.Fatalf("the invoice opened with %v", first.Opening)
	}
	c.want(http.StatusCreated, "POST", "/api/imports", jsonBody(t, without(first.confirm(), "opening_cents")))
	if _, got := invoice(); got.Cents != 100000-3000-14000-20000 || got.PaidCents != 20000 || got.CarriedCents != 0 {
		t.Errorf("without the balance: %+v", got)
	}

	// The same file has nothing new but the balance.
	again := c.review(file, "")
	if again.Known != 5 || len(again.Items) != 0 || again.Opening == nil {
		t.Fatalf("reviewing again: %+v", again)
	}
	c.want(http.StatusUnprocessableEntity, "POST", "/api/imports", jsonBody(t, without(again.confirm(), "opening_cents")))
	c.want(http.StatusUnprocessableEntity, "POST", "/api/imports", jsonBody(t, with(again.confirm(), "opening_cents", 100000000001)))
	only := again.confirm()
	c.want(http.StatusCreated, "POST", "/api/imports", jsonBody(t, only))
	cycle, got := invoice()
	if got.Cents != 77001 || got.PaidCents != 20000 || got.CarriedCents != 14001 {
		t.Errorf("the bank says 770,01: %+v", got)
	}
	if cycle.Totals.Occasional != 100000-3000-14000 {
		t.Errorf("paying the invoice changed the spending: %+v", cycle.Totals)
	}
	if last := c.review(file, ""); last.Opening != nil {
		t.Errorf("the balance is already known, and came again: %d", *last.Opening)
	}
	// It stays the same when the cycle is seen after its end.
	past := c.cycle("today=" + opened.AddMonths(1).AddDays(20).String() + "&id=" + cycle.ID.String())
	if len(past.Cards) != 0 || len(past.Invoices) != 1 || past.Invoices[0] != got {
		t.Errorf("seen later: %+v", past.Invoices)
	}
	if next := c.cycle("today=" + day + "&id=" + cycle.ID.Add(1).String()); len(next.Invoices) != 0 {
		t.Errorf("an invoice that did not open yet: %+v", next.Invoices)
	}
	c.want(noContent, "DELETE", "/api/imports/"+only["id"].(uuid.UUID).String())
	if _, got := invoice(); got.CarriedCents != 0 {
		t.Errorf("the balance outlived its import: %+v", got)
	}

	// The balance of an invoice that closed may mean something else.
	closed := statementFile(t, "card.ofx")
	closed = strings.NewReplacer("DTSTART>2026", "DTSTART>2025", "DTEND>2026", "DTEND>2025").Replace(closed)
	if got := c.review(closed, ""); got.Opening != nil {
		t.Errorf("a closed invoice opened with %d", *got.Opening)
	}
}

// The invoice came, and an instalment expected in it did not.
func TestMissingInstalment(t *testing.T) {
	t.Parallel()
	c, _, _ := twoUsers(t)
	c.account("credit_card", "Cartão")
	_, opened := openInvoice("0.00")
	last := opened.AddMonths(-1)
	missing := func() (names []string) {
		t.Helper()
		for _, p := range call[[]store.Plan](c, http.StatusOK, "GET", "/api/plans?from="+last.String(), nil) {
			for _, i := range p.Installments {
				if i.Missing {
					names = append(names, fmt.Sprintf("%s %d", p.Description, i.Number))
				}
			}
		}
		slices.Sort(names)
		return names
	}
	c.importFile(invoiceFile(last, "0.00", "1 -50.00 Loja A - Parcela 1/3", "1 -70.00 Loja B - Parcela 1/4", "2 -9.00 Loja C - Parcela 2/3"))
	if got := missing(); len(got) != 0 {
		t.Errorf("the next invoice was not imported yet: %v", got)
	}
	c.importFile(invoiceFile(opened, "0.00", "0 -50.00 Loja A - Parcela 2/3", "1 -20.00 Loja D - Parcela 1/2"))
	if got := missing(); !slices.Equal(got, []string{"Loja B 2", "Loja C 3"}) {
		t.Errorf("missing: %v", got) // and not the ones of the months to come
	}

	// Ending it takes the ones after it too.
	for _, p := range call[[]store.Plan](c, http.StatusOK, "GET", "/api/plans?from="+last.String(), nil) {
		if p.Description == "Loja B" {
			c.want(noContent, "DELETE", "/api/plans/"+p.ID.String()+"/expected?after="+p.Installments[1].Date.AddDays(-1).String())
		}
	}
	if got := missing(); !slices.Equal(got, []string{"Loja C 3"}) {
		t.Errorf("after ending one: %v", got)
	}
}

// The bank also exports the invoices that did not open yet, and knows better what comes in them.
func TestForecastFromTheBank(t *testing.T) {
	t.Parallel()
	c, bia, db := twoUsers(t)
	card := c.account("credit_card", "Cartão")
	leo := c.person("Léo")
	open, opened := openInvoice("0.00", "1 -150.00 Loja A - Parcela 1/3", "1 -70.00 Loja B - Parcela 2/3", "1 -30.05 Loja C - Parcela 1/4", "1 -50.00 Loja D - Parcela 3/12")
	next := invoiceFile(opened.AddMonths(1), "-285.00", "1 -120.00 Loja A - Parcela 2/3", "1 -30.00 Loja C - Parcela 2/4", "1 -50.00 Loja D - Parcela 4/12",
		"1 -80.00 Loja E - Parcela 1/2", "2 -5.00 Padaria")
	where := "?account_id=" + card.ID.String()

	c.want(http.StatusUnprocessableEntity, "POST", "/api/imports/review", ofx(next)) // no way to know its month yet
	body := c.review(open, "").confirm()
	for _, item := range body["items"].([]fields) {
		if item["description"] == "Loja A" {
			item["shares"] = []fields{share(leo, 7500)}
		}
	}
	c.want(http.StatusCreated, "POST", "/api/imports", jsonBody(t, body))
	before := everything(t, db)

	type change struct {
		name     string
		was, now int64 // 0 for null
	}
	forecast := func() (store.Forecast, map[string]change, map[string]string) {
		t.Helper()
		review := c.review(next, "")
		if review.Forecast == nil || len(review.Items) != 0 || review.Opening != nil {
			t.Fatalf("not a forecast: %+v", review)
		}
		changes, ids := map[string]change{}, map[string]string{}
		for _, i := range review.Forecast.Items {
			got := change{name: i.Description}
			if i.WasCents != nil {
				got.was = *i.WasCents
			}
			if i.Cents != nil {
				got.now = *i.Cents
			}
			if (i.TransactionID == nil) != (got.was == 0) {
				t.Errorf("%+v", i)
			}
			if i.TransactionID != nil {
				ids[i.Description] = i.TransactionID.String()
			}
			changes[i.Description] = got
		}
		return *review.Forecast, changes, ids
	}
	got, changes, ids := forecast()
	want := map[string]change{"Loja A": {"Loja A", -15000, -12000}, "Loja B": {"Loja B", -7000, 0}, "Loja C": {"Loja C", -3005, -3000}, "Loja E": {"Loja E", 0, -8000}}
	if !maps.Equal(changes, want) || got.Same != 1 || got.Others != 1 || got.TotalCents != -28000 {
		t.Errorf("%+v, changes %+v", got, changes)
	}
	if everything(t, db) != before {
		t.Error("the review changed something")
	}

	c.want(http.StatusUnprocessableEntity, "POST", "/api/forecast", ofx(next))
	c.want(http.StatusUnprocessableEntity, "POST", "/api/forecast"+where+"&keep=x", ofx(next))
	c.want(http.StatusUnprocessableEntity, "POST", "/api/forecast"+where, ofx(open)) // already going on
	bia.want(http.StatusUnprocessableEntity, "POST", "/api/forecast"+where, ofx(next))
	if everything(t, db) != before {
		t.Error("a refused forecast changed something")
	}

	c.want(noContent, "POST", "/api/forecast"+where+"&keep="+ids["Loja B"], ofx(next))
	if got, changes, _ := forecast(); len(changes) != 1 || changes["Loja B"].was != -7000 || got.Same != 4 {
		t.Errorf("only the one that stayed is different: %+v", got)
	}
	c.want(noContent, "POST", "/api/forecast"+where, ofx(next))
	after := everything(t, db)
	c.want(noContent, "POST", "/api/forecast"+where, ofx(next)) // sent twice
	if got, changes, _ := forecast(); len(changes) != 0 || got.Same != 4 || everything(t, db) != after {
		t.Errorf("repeating it: %+v", got)
	}

	amounts := map[string][]int64{}
	for _, p := range call[[]store.Plan](c, http.StatusOK, "GET", "/api/plans?from="+opened.String(), nil) {
		for _, i := range p.Installments {
			amounts[p.Description] = append(amounts[p.Description], i.AmountCents)
			if happened := p.Description != "Loja E" && i.Date.Before(opened.AddMonths(1)); i.Expected == happened {
				t.Errorf("%s %d, expected %v", p.Description, i.Number, i.Expected)
			}
			if p.Description == "Loja A" && i.SharedCents != -i.AmountCents/2 {
				t.Errorf("the half of Léo in %d is %d", i.AmountCents, i.SharedCents)
			}
		}
	}
	for name, want := range map[string][]int64{"Loja A": {-15000, -12000, -12000}, "Loja B": {-7000}, "Loja C": {-3005, -3000, -3000, -3000}, "Loja E": {-8000, -8000}} {
		if !slices.Equal(amounts[name], want) {
			t.Errorf("%s: %v, want %v", name, amounts[name], want)
		}
	}
	// Nothing of it is confirmed, so the invoice can be imported when it opens.
	if n := count(t, db, `SELECT count(*) FROM import_entries`); n != 4 {
		t.Errorf("%d entries", n)
	}
}

func TestImportTwiceChangesNothing(t *testing.T) {
	t.Parallel()
	c, _, db := twoUsers(t)
	c.account("credit_card", "Cartão")
	file := statementFile(t, "card.ofx")

	first := c.review(file, "")
	if first.AccountKind != "credit_card" || first.AccountID == nil || first.Known != 0 || len(first.Items) != 10 {
		t.Fatalf("review: %+v", first)
	}
	if n := count(t, db, `SELECT count(*) FROM transactions`); n != 0 {
		t.Errorf("the review recorded %d transactions", n)
	}
	body := first.confirm()
	c.want(http.StatusCreated, "POST", "/api/imports", jsonBody(t, body))
	before := everything(t, db)

	c.want(http.StatusOK, "POST", "/api/imports", jsonBody(t, body)) // the answer was lost
	c.want(http.StatusConflict, "POST", "/api/imports", jsonBody(t, with(body, "id", uuid.New())))
	if again := c.review(file, ""); again.Known != 10 || len(again.Items) != 0 {
		t.Errorf("reviewing again: %d known, %d to import", again.Known, len(again.Items))
	}
	if everything(t, db) != before {
		t.Error("importing again changed something")
	}

	// The file has the first of 3 and the tenth of 12, so 2 and 2 are still to come.
	plans := call[[]store.Plan](c, http.StatusOK, "GET", "/api/plans?from=2026-12-01", nil)
	if len(plans) != 2 {
		t.Fatalf("plans: %+v", plans)
	}
	for i, want := range []struct {
		description string
		numbers     []int
		last        string
		cents       int64
	}{{"Eletro Exemplo", []int{10, 11, 12}, "2027-01-25", -18900}, {"Loja Exemplo", []int{1, 2, 3}, "2027-02-05", -9999}} {
		p := plans[i]
		var numbers []int
		for j, n := range p.Installments {
			numbers = append(numbers, n.Number)
			if n.Expected != (j > 0) || n.AmountCents != want.cents {
				t.Errorf("%s: %+v", want.description, n)
			}
		}
		if p.Description != want.description || !slices.Equal(numbers, want.numbers) || p.Installments[2].Date.String() != want.last {
			t.Errorf("plan %+v, want %+v", p, want)
		}
	}
	if left := call[[]store.Plan](c, http.StatusOK, "GET", "/api/plans?from=2027-01-26", nil); len(left) != 1 {
		t.Errorf("after the end of the first: %+v", left)
	}
}

func TestNextStatementConfirmsTheExpectedInstalment(t *testing.T) {
	t.Parallel()
	c, _, db := twoUsers(t)
	c.account("credit_card", "Cartão")
	file := statementFile(t, "card.ofx")
	first := c.importFile(file)
	afterFirst := everything(t, db)

	next := strings.NewReplacer("c-6", "n-6", "c-7", "n-7", "Parcela 1/3", "Parcela 2/3", "Parcela 10/12", "Parcela 11/12",
		"-99.99", "-99.98", "20261205", "20261226", "20261125", "20261226").Replace(file)
	review := c.review(next, "")
	if review.Known != 8 || len(review.Items) != 2 {
		t.Fatalf("%d known, %d new", review.Known, len(review.Items))
	}
	for _, item := range review.Items {
		if match, _ := item["match"].(map[string]any); match["sure"] != true || match["expected"] != true {
			t.Errorf("not matched: %+v", item)
		}
	}
	body := review.confirm()
	c.want(http.StatusCreated, "POST", "/api/imports", jsonBody(t, body))
	for _, p := range call[[]store.Plan](c, http.StatusOK, "GET", "/api/plans?from=2026-12-01", nil) {
		if len(p.Installments) != 3 || p.Installments[1].Expected || p.Installments[1].Date.String() != "2026-12-26" || !p.Installments[2].Expected {
			t.Errorf("%+v", p)
		}
		// The first one had a cent more, which the ones to come also lose.
		if p.Installments[2].AmountCents != p.Installments[1].AmountCents || (p.Count == 3 && p.Installments[2].AmountCents != -9998) {
			t.Errorf("the last one did not follow the bank: %+v", p)
		}
	}

	c.want(http.StatusConflict, "DELETE", "/api/imports/"+first) // not before the later one
	c.want(http.StatusNoContent, "DELETE", "/api/imports/"+body["id"].(uuid.UUID).String())
	if everything(t, db) != afterFirst {
		t.Error("undoing the second import did not bring back the first state")
	}
	c.want(http.StatusNoContent, "DELETE", "/api/imports/"+first)
	c.want(http.StatusNotFound, "DELETE", "/api/imports/"+first)
	if left := everything(t, db); strings.Contains(left, "key") || strings.Contains(left, "Loja") {
		t.Errorf("undoing everything left %s", left)
	}
}

func TestImportReconcilesWithWhatWasWrittenByHand(t *testing.T) {
	t.Parallel()
	c, _, db := twoUsers(t)
	card := c.account("credit_card", "Cartão")
	food := call[store.Category](c, http.StatusCreated, "POST", "/api/categories", fields{"name": "Comida"}).ID
	byHand := func(day string, cents int64, description string) string {
		body := with(purchase(card.ID, day, cents, description), "category_id", food)
		c.want(http.StatusCreated, "POST", "/api/transactions", jsonBody(t, body))
		return body["id"].(uuid.UUID).String()
	}
	bakery := byHand("2026-12-19", -8990, "Bolo de aniversário") // same amount
	coffee := byHand("2026-12-15", -3000, "Café e prosa")        // without the tip
	shop := byHand("2026-12-05", -29997, "Tênis")                // the whole purchase at once
	before := everything(t, db)

	review := c.review(statementFile(t, "card.ofx"), "")
	for description, want := range map[string]struct {
		id   string
		sure bool
	}{"Padaria Exemplo": {bakery, true}, "Loja Exemplo": {shop, false}, "Café & Prosa": {coffee, false}} {
		item := review.item(t, description)
		match, _ := item["match"].(map[string]any)
		if match["transaction_id"] != want.id || match["sure"] != want.sure || match["category_id"] != food.String() {
			t.Errorf("%s: %+v", description, item)
		}
	}
	if got := review.item(t, "Padaria Exemplo"); got["category_id"] != nil { // in case the user says that they are two
		t.Errorf("a new store has the category of what it was paired with: %v", got)
	}
	body := review.confirm()
	c.want(http.StatusCreated, "POST", "/api/imports", jsonBody(t, body))

	found := map[string]store.Transaction{}
	for _, got := range c.transactions("2026-11-01", "2027-10-31") {
		found[got.ID.String()] = got
	}
	if got := found[bakery]; got.Date.String() != "2026-12-20" || got.Description != "Bolo de aniversário" || got.CategoryID == nil {
		t.Errorf("the bakery became %+v", got)
	}
	if got := found[coffee]; got.AmountCents != -3500 {
		t.Errorf("the coffee became %+v", got)
	}
	if got := found[shop]; got.AmountCents != -9999 || got.Installment == nil || got.Installment.Number != 1 {
		t.Errorf("the shoes became %+v", got)
	}
	if n := count(t, db, `SELECT count(*) FROM transactions WHERE NOT expected`); n != 10 {
		t.Errorf("%d transactions for 10 entries", n)
	}

	c.want(http.StatusNoContent, "DELETE", "/api/imports/"+body["id"].(uuid.UUID).String())
	if after := everything(t, db); after != before {
		t.Errorf("undoing did not bring back what was written by hand\nbefore %s\nafter  %s", before, after)
	}
}

func TestIgnoredAndDeletedEntriesDoNotComeBack(t *testing.T) {
	t.Parallel()
	c, _, _ := twoUsers(t)
	c.account("credit_card", "Cartão")
	file := statementFile(t, "card.ofx")
	body := c.review(file, "").confirm()
	body["items"].([]fields)[1]["action"] = "ignore"
	c.want(http.StatusCreated, "POST", "/api/imports", jsonBody(t, body))

	for _, got := range c.transactions("2026-12-01", "2026-12-31") {
		if got.Description == "Padaria Exemplo" {
			t.Error("the ignored entry was recorded")
		}
		if got.Description == "Software *Exemplo" {
			c.want(http.StatusNoContent, "DELETE", "/api/transactions/"+got.ID.String())
		}
	}
	if again := c.review(file, ""); again.Known != 10 {
		t.Errorf("%d known, and %v came back", again.Known, again.Items)
	}
	imports := call[[]store.Import](c, http.StatusOK, "GET", "/api/imports", nil)
	if len(imports) != 1 || imports[0].Created != 9 || imports[0].Ignored != 1 || !imports[0].Latest {
		t.Errorf("imports: %+v", imports)
	}
}

func TestCategoryIsRememberedByStore(t *testing.T) {
	t.Parallel()
	c, _, _ := twoUsers(t)
	card := c.account("credit_card", "Cartão")
	suggested := func(description string) any {
		return call[fields](c, http.StatusOK, "GET", "/api/suggestion?date=2026-12-01&description="+description, nil)["category_id"]
	}
	categories := call[[]store.Category](c, http.StatusOK, "GET", "/api/categories", nil)
	if got := suggested("Padaria"); got != nil {
		t.Errorf("a new store has %v", got)
	}
	for i, day := range []string{"2026-10-01", "2026-09-01"} { // the last choice counts, not the last purchase
		body := with(purchase(card.ID, day, -100, "PADARIA EXEMPLO"), "category_id", categories[i].ID)
		c.want(http.StatusCreated, "POST", "/api/transactions", jsonBody(t, body))
	}
	if got := suggested("padaria+exemplo"); got != categories[1].ID.String() {
		t.Errorf("suggested %v", got)
	}
	if got := c.review(statementFile(t, "card.ofx"), "").item(t, "Padaria Exemplo"); got["category_id"] != categories[1].ID.String() {
		t.Errorf("reviewed %+v", got)
	}
}

func TestReviewNeedsAnAccountOfTheSameKind(t *testing.T) {
	t.Parallel()
	c, _, _ := twoUsers(t)
	file := statementFile(t, "checking.ofx")
	card := c.account("credit_card", "Cartão")
	if got := c.review(file, ""); got.AccountID != nil || got.AccountKind != "checking" || len(got.Items) != 0 {
		t.Errorf("without an account: %+v", got)
	}
	c.want(http.StatusUnprocessableEntity, "POST", "/api/imports/review?account_id="+card.ID.String(), ofx(file))
	one, two := c.account("checking", "Um"), c.account("checking", "Dois")
	if got := c.review(file, ""); got.AccountID != nil {
		t.Errorf("chose %v between %v and %v", got.AccountID, one.ID, two.ID)
	}
	if got := c.review(file, "?account_id="+two.ID.String()); got.AccountID == nil || *got.AccountID != two.ID || len(got.Items) != 9 {
		t.Errorf("chosen account: %+v", got)
	}

	c.want(http.StatusUnprocessableEntity, "POST", "/api/imports/review", ofx("date,title,amount"))
	c.want(http.StatusUnsupportedMediaType, "POST", "/api/imports/review", withBody(file))
	c.want(http.StatusRequestEntityTooLarge, "POST", "/api/imports/review", ofx(strings.Repeat("a", 1<<20+1)))
}

func TestInvalidImports(t *testing.T) {
	t.Parallel()
	c, _, db := twoUsers(t)
	card := c.account("credit_card", "Cartão")
	valid := c.review(statementFile(t, "card.ofx"), "").confirm()
	item := valid["items"].([]fields)[1]
	only := func(changed fields) fields { return with(valid, "items", []fields{changed}) }

	for name, body := range map[string]fields{
		"no items": with(without(valid, "opening_cents"), "items", []fields{}), "repeated key": with(valid, "items", []fields{item, item}),
		"no key": only(without(item, "key")), "no action": only(without(item, "action")), "link to nothing": only(with(item, "action", "link")),
		"no amount": only(with(item, "amount_cents", 0)), "wrong kind": only(with(item, "kind", "income")),
		"instalment past the end":    only(with(item, "installment", fields{"number": 4, "count": 3})),
		"account that is not theirs": with(valid, "account_id", uuid.New()), "category that is not theirs": only(with(item, "category_id", uuid.New())),
		"no dates": without(valid, "from"),
	} {
		if res := c.do("POST", "/api/imports", jsonBody(t, body)); res.StatusCode != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d", name, res.StatusCode)
		}
	}

	// A failure in the last item leaves nothing of the first ones.
	items := slices.Clone(valid["items"].([]fields))
	items[9] = with(with(items[9], "action", "link"), "transaction_id", uuid.New())
	c.want(http.StatusConflict, "POST", "/api/imports", jsonBody(t, with(valid, "items", items)))
	if n := count(t, db, `SELECT (SELECT count(*) FROM transactions) + (SELECT count(*) FROM imports) + (SELECT count(*) FROM plans)`); n != 0 {
		t.Errorf("a refused import left %d rows", n)
	}

	// The same transaction does not confirm entries of two files.
	bought := purchase(card.ID, "2026-12-20", -8990, "Padaria")
	c.want(http.StatusCreated, "POST", "/api/transactions", jsonBody(t, bought))
	link := with(with(item, "action", "link"), "transaction_id", bought["id"])
	c.want(http.StatusCreated, "POST", "/api/imports", jsonBody(t, only(link)))
	c.want(http.StatusConflict, "POST", "/api/imports", jsonBody(t, with(only(with(link, "key", strings.Repeat("a", 64))), "id", uuid.New())))
}

func TestPlans(t *testing.T) {
	t.Parallel()
	c, _, _ := twoUsers(t)
	card := c.account("credit_card", "Cartão")
	body := fields{"id": uuid.New(), "account_id": card.ID, "date": "2027-01-31", "total_cents": -10000, "description": "Tênis", "count": 3}
	c.want(http.StatusCreated, "POST", "/api/plans", jsonBody(t, body))
	c.want(http.StatusOK, "POST", "/api/plans", jsonBody(t, body))
	got := call[[]store.Plan](c, http.StatusOK, "GET", "/api/plans?from=2027-01-01", nil)
	if len(got) != 1 || len(got[0].Installments) != 3 {
		t.Fatalf("%+v", got)
	}
	for i, want := range []struct {
		date  string
		cents int64
	}{{"2027-01-31", -3334}, {"2027-02-28", -3333}, {"2027-03-31", -3333}} {
		if n := got[0].Installments[i]; n.Date.String() != want.date || n.AmountCents != want.cents || n.Expected != (i > 0) {
			t.Errorf("instalment %d: %+v", i+1, n)
		}
	}

	// The category given to one goes to the ones to come.
	category := call[[]store.Category](c, http.StatusOK, "GET", "/api/categories", nil)[0].ID
	edited := with(purchase(card.ID, "2027-01-31", -3334, "Tênis"), "category_id", category)
	c.want(http.StatusOK, "PUT", "/api/transactions/"+got[0].Installments[0].TransactionID.String(), jsonBody(t, without(edited, "id")))
	for _, n := range c.transactions("2027-01-01", "2027-12-31") {
		if n.CategoryID == nil || *n.CategoryID != category {
			t.Errorf("without the category: %+v", n)
		}
	}

	path := "/api/plans/" + body["id"].(uuid.UUID).String()
	c.want(http.StatusNoContent, "DELETE", path+"/expected?after=2027-02-28") // paid in advance
	if left := c.transactions("2027-01-01", "2027-12-31"); len(left) != 2 {
		t.Errorf("after paying in advance: %+v", left)
	}
	c.want(http.StatusNoContent, "DELETE", path)
	if left := c.transactions("2027-01-01", "2027-12-31"); len(left) != 0 {
		t.Errorf("after deleting: %+v", left)
	}

	// "I am at 4 of 10": the first three are not recorded.
	c.want(http.StatusCreated, "POST", "/api/plans", jsonBody(t, with(with(with(body, "id", uuid.New()), "count", 10), "current", 4)))
	got = call[[]store.Plan](c, http.StatusOK, "GET", "/api/plans?from=2027-01-01", nil)
	if len(got) != 1 || len(got[0].Installments) != 7 || got[0].Installments[0].Number != 4 || got[0].Installments[6].Date.String() != "2027-07-31" {
		t.Errorf("%+v", got)
	}

	for field, value := range map[string]any{
		"count": 1, "current": 4, "total_cents": 10000, "description": " ", "date": "2099-12-01", "account_id": uuid.New(),
	} {
		c.want(http.StatusUnprocessableEntity, "POST", "/api/plans", jsonBody(t, with(with(body, "id", uuid.New()), field, value)))
	}
}

func TestImportsAreIsolated(t *testing.T) {
	t.Parallel()
	for name, onlyTheCode := range map[string]bool{"both barriers": false, "only the filter in the code": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ana, bia, db := twoUsers(t)
			if onlyTheCode {
				conn := connect(t, db.owner)
				for _, table := range []string{"accounts", "categories", "transactions", "plans", "imports", "import_entries"} {
					exec(t, conn, "ALTER TABLE "+table+" DISABLE ROW LEVEL SECURITY")
				}
			}
			file := statementFile(t, "card.ofx")
			ana.account("credit_card", "Cartão")
			food := call[store.Category](ana, http.StatusCreated, "POST", "/api/categories", fields{"name": "Comida"}).ID
			body := ana.review(file, "").confirm()
			for _, item := range body["items"].([]fields) {
				item["category_id"] = food
			}
			ana.want(http.StatusCreated, "POST", "/api/imports", jsonBody(t, body))
			plan := call[[]store.Plan](ana, http.StatusOK, "GET", "/api/plans?from=2026-01-01", nil)[0]

			own := bia.account("credit_card", "Cartão")
			if got := bia.review(file, ""); got.Known != 0 || got.item(t, "Padaria Exemplo")["category_id"] != nil || got.item(t, "Loja Exemplo")["match"] != nil {
				t.Errorf("the review of Bia knows about Ana: %+v", got)
			}
			if got := call[[]store.Import](bia, http.StatusOK, "GET", "/api/imports", nil); len(got) != 0 {
				t.Errorf("Bia sees %+v", got)
			}
			if got := call[[]store.Plan](bia, http.StatusOK, "GET", "/api/plans?from=2026-01-01", nil); len(got) != 0 {
				t.Errorf("Bia sees %+v", got)
			}
			if got := call[fields](bia, http.StatusOK, "GET", "/api/suggestion?date=2026-12-01&description=padaria+exemplo", nil); got["category_id"] != nil {
				t.Errorf("Bia is offered %v", got)
			}
			before := everything(t, db)
			bia.want(http.StatusNotFound, "DELETE", "/api/imports/"+body["id"].(uuid.UUID).String())
			bia.want(http.StatusNotFound, "DELETE", "/api/plans/"+plan.ID.String())
			bia.want(http.StatusNotFound, "DELETE", "/api/plans/"+plan.ID.String()+"/expected?after=2026-01-01")
			steal := with(with(body, "account_id", own.ID), "items", []fields{
				with(with(without(body["items"].([]fields)[8], "category_id"), "action", "link"), "transaction_id", plan.Installments[1].TransactionID)})
			bia.want(http.StatusConflict, "POST", "/api/imports", jsonBody(t, steal))
			if everything(t, db) != before {
				t.Error("Bia changed something of Ana")
			}
			if !onlyTheCode {
				conn := connect(t, db.app)
				for _, table := range []string{"plans", "imports", "import_entries"} {
					seesOnlyOwnRows(t, conn, ana.user().ID, table, "user_id")
				}
			}
		})
	}
}

// The columns added to the transactions have to make sense for those recorded before.
func TestMigrationOfOldTransactions(t *testing.T) {
	t.Parallel()
	db := emptyDatabase(t)
	conn := connect(t, db.owner)
	must(t, pgx.BeginFunc(t.Context(), conn, func(tx pgx.Tx) error {
		if _, err := tx.Exec(t.Context(), `CREATE TABLE schema_migrations (name text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())`); err != nil {
			return err
		}
		for _, name := range []string{"0001_access.sql", "0002_users.sql", "0003_ledger.sql"} {
			sql, err := os.ReadFile("../../internal/store/migrations/" + name)
			must(t, err)
			if _, err := tx.Exec(t.Context(), string(sql)); err != nil {
				return err
			}
			if _, err := tx.Exec(t.Context(), `INSERT INTO schema_migrations (name) VALUES ($1)`, "migrations/"+name); err != nil {
				return err
			}
		}
		_, err := tx.Exec(t.Context(), `
			INSERT INTO users (name) VALUES ('ana');
			INSERT INTO accounts (user_id, kind, name) SELECT id, kind, kind FROM users, unnest(ARRAY['checking', 'credit_card']) kind;
			INSERT INTO transactions (id, user_id, account_id, date, amount_cents, description)
			SELECT uuidv7(), user_id, id, '2026-12-01', cents, 'Loja' FROM accounts, unnest(ARRAY[-100, 100]) cents;
			INSERT INTO transactions (id, user_id, account_id, date, amount_cents, description)
			SELECT uuidv7(), user_id, id, '2026-12-02', -1, d FROM accounts, unnest(ARRAY['Pão de Açúcar 12', 'Café & Prosa', '99', 'Uber *TRIP']) d WHERE kind = 'checking'`)
		return err
	}))
	_, err := store.Migrate(t.Context(), db.owner)
	must(t, err)
	rows, err := connect(t, db.admin).Query(t.Context(), `
		SELECT a.kind || ' ' || t.amount_cents || ' ' || t.kind || ' ' || t.store
		FROM transactions t JOIN accounts a ON a.id = t.account_id WHERE t.description = 'Loja' ORDER BY 1`)
	must(t, err)
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	must(t, err)
	if want := []string{"checking -100 expense loja", "checking 100 income loja", "credit_card -100 expense loja", "credit_card 100 refund loja"}; !slices.Equal(got, want) {
		t.Errorf("migrated to %v", got)
	}
	// The SQL and the Go code have to agree about what a store is.
	rows, err = connect(t, db.admin).Query(t.Context(), `SELECT description, store FROM transactions`)
	must(t, err)
	var description, name string
	_, err = pgx.ForEachRow(rows, []any{&description, &name}, func() error {
		if want := statement.Store(description); name != want {
			t.Errorf("the store of %q is %q, want %q", description, name, want)
		}
		return nil
	})
	must(t, err)
}

// An old purchase whose first instalments were never imported is not the place for a new one.
func TestEqualPurchasesAtDifferentTimesAreTwoPlans(t *testing.T) {
	t.Parallel()
	c, _, _ := twoUsers(t)
	c.account("credit_card", "Cartão")
	entry := func(id, day, number string) string {
		file := statementFile(t, "card.ofx")
		start, end := strings.Index(file, "<STMTTRN>"), strings.LastIndex(file, "</STMTTRN>")
		return file[:start] + "<STMTTRN><DTPOSTED>" + day + "<TRNAMT>-100.00<FITID>" + id + "<MEMO>Loja - Parcela " + number + file[end:]
	}
	c.importFile(entry("a", "20260601", "2/3"))
	c.importFile(entry("b", "20260520", "1/3")) // the one that was missing
	if plans := call[[]store.Plan](c, http.StatusOK, "GET", "/api/plans?from=2026-01-01", nil); len(plans) != 1 || len(plans[0].Installments) != 3 {
		t.Fatalf("the missing instalment did not join its purchase: %+v", plans)
	}
	c.importFile(entry("c", "20261101", "2/3"))
	c.importFile(entry("d", "20270301", "1/3"))
	plans := call[[]store.Plan](c, http.StatusOK, "GET", "/api/plans?from=2026-01-01", nil)
	if len(plans) != 3 || len(plans[1].Installments) != 2 || len(plans[2].Installments) != 3 {
		t.Errorf("plans: %+v", plans)
	}
}

func TestDeletedAndBroughtBackStillBelongsToTheImport(t *testing.T) {
	t.Parallel()
	c, _, db := twoUsers(t)
	c.account("credit_card", "Cartão")
	id := c.importFile(statementFile(t, "card.ofx"))
	for _, got := range c.transactions("2026-12-01", "2026-12-31") {
		if got.Description != "Padaria Exemplo" {
			continue
		}
		c.want(http.StatusNoContent, "DELETE", "/api/transactions/"+got.ID.String())
		again := with(purchase(got.AccountID, got.Date.String(), got.AmountCents, got.Description), "id", got.ID)
		c.want(http.StatusGone, "POST", "/api/transactions", jsonBody(t, again))
		c.want(http.StatusCreated, "POST", "/api/transactions?restore=true", jsonBody(t, again))
		c.want(http.StatusOK, "POST", "/api/transactions", jsonBody(t, again))
	}
	c.want(http.StatusNoContent, "DELETE", "/api/imports/"+id)
	if n := count(t, db, `SELECT count(*) FROM transactions`); n != 0 {
		t.Errorf("undoing the import left %d transactions", n)
	}
}

// Renaming a purchase written by hand moves it to another store, but the name that came from
// the bank keeps being the one to recognize.
func TestRenamingAndTheStore(t *testing.T) {
	t.Parallel()
	c, _, db := twoUsers(t)
	card := c.account("credit_card", "Cartão")
	c.importFile(statementFile(t, "card.ofx"))
	byHand := purchase(card.ID, "2026-10-01", -100, "Mercdo")
	c.want(http.StatusCreated, "POST", "/api/transactions", jsonBody(t, byHand))
	c.want(http.StatusOK, "PUT", "/api/transactions/"+byHand["id"].(uuid.UUID).String(), jsonBody(t, without(with(byHand, "description", "Mercado"), "id")))
	for _, got := range c.transactions("2026-12-20", "2026-12-20") {
		renamed := without(purchase(card.ID, "2026-12-20", got.AmountCents, "Bolo da Ana"), "id")
		c.want(http.StatusOK, "PUT", "/api/transactions/"+got.ID.String(), jsonBody(t, renamed))
	}
	for name, want := range map[string]int{"mercado": 1, "mercdo": 0, "padariaexemplo": 1, "bolodaana": 0} {
		if n := count(t, db, `SELECT count(*) FROM transactions WHERE store = $1`, name); n != want {
			t.Errorf("%d transactions in the store %s, want %d", n, name, want)
		}
	}
}
