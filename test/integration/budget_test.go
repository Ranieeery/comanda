package integration

import (
	"encoding/json"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Ranieeery/comanda/internal/date"
	"github.com/Ranieeery/comanda/internal/store"
)

const noContent = http.StatusNoContent

func (c *client) cycle(query string) store.Cycle {
	c.t.Helper()
	return call[store.Cycle](c, http.StatusOK, "GET", "/api/cycle?"+query, nil)
}

func (c *client) put(status int, path string, body any) {
	c.t.Helper()
	c.want(status, "PUT", path, jsonBody(c.t, body))
}

func (c *client) card(due any, limit any) store.Account {
	c.t.Helper()
	card := c.account("credit_card", "Cartão")
	return call[store.Account](c, http.StatusOK, "PUT", "/api/accounts/"+card.ID.String()+"/card", fields{"due_day": due, "limit_cents": limit})
}

func (c *client) fixed(account uuid.UUID, name string, cents, day int, from string) string {
	c.t.Helper()
	id := uuid.New()
	body := fields{"id": id, "name": name, "amount_cents": cents, "estimated": false, "day": day, "account_id": account, "from": from}
	c.want(noContent, "POST", "/api/fixed", jsonBody(c.t, body))
	c.want(noContent, "POST", "/api/fixed", jsonBody(c.t, body)) // sent twice
	return id.String()
}

// The rule of the product, from an empty app to the number.
func TestHowMuchCanIStillSpend(t *testing.T) {
	t.Parallel()
	c, _, _ := twoUsers(t)
	if got := c.cycle("today=2026-12-23"); got.ByCard || got.From.String() != "2026-12-01" || got.To.String() != "2026-12-31" || got.Plan != nil || got.DaysLeft != 9 {
		t.Errorf("without a card: %+v", got)
	}
	card, bank := c.card(1, 500000), c.account("checking", "Conta")
	start := c.cycle("today=2026-12-23")
	if start.ID.String() != "2027-01" || start.From.String() != "2026-11-24" || start.To.String() != "2026-12-24" || start.DaysLeft != 2 || !start.ByCard || !start.Current {
		t.Fatalf("with a card: %+v", start)
	}

	c.put(noContent, "/api/cycles/2027-01/plan", fields{"income_cents": 480000, "save_cents": 80000})
	rent := c.fixed(bank.ID, "Aluguel", 150000, 5, "2027-01")
	power := c.fixed(bank.ID, "Luz", 20000, 10, "2027-01")
	record := func(account uuid.UUID, day string, cents int64, extra fields) fields {
		body := purchase(account, day, cents, "Loja")
		for k, v := range extra {
			body[k] = v
		}
		c.want(http.StatusCreated, "POST", "/api/transactions", jsonBody(t, body))
		return body
	}
	record(card.ID, "2026-12-20", -30000, nil)
	record(bank.ID, "2026-11-24", -10000, nil) // first day, by Pix
	record(card.ID, "2026-12-25", -7000, nil)  // closing day: next cycle
	record(card.ID, "2026-12-21", 5000, fields{"kind": "refund"})
	record(bank.ID, "2026-12-10", -90000, fields{"kind": "transfer"})
	record(bank.ID, "2026-12-05", 480000, nil)
	paid := record(bank.ID, "2026-12-11", -23000, fields{"fixed_id": power})
	c.want(http.StatusCreated, "POST", "/api/plans", jsonBody(t, fields{
		"id": uuid.New(), "account_id": card.ID, "date": "2026-11-24", "total_cents": -90000, "description": "Tênis", "count": 3}))

	got := c.cycle("today=2026-12-23")
	// 4800 - 800 - (1500 + 230) - 300 - (300 + 100 - 50)
	if got.Totals.Fixed != 173000 || got.Totals.Installments != 30000 || got.Totals.Occasional != 35000 || got.Totals.Received != 480000 || got.Left != 162000 {
		t.Errorf("%+v, left %d", got.Totals, got.Left)
	}
	if len(got.Fixed) != 2 || got.Fixed[0].PaidCents != nil || got.Fixed[1].PaidCents == nil || *got.Fixed[1].PaidCents != 23000 {
		t.Errorf("fixed: %+v", got.Fixed)
	}
	// Limit 5000, minus the open invoice (300 + 300 - 50) and what comes later (70 + 2 x 300).
	if len(got.Cards) != 1 || got.Cards[0].InvoiceCents != 55000 || *got.Cards[0].FreeCents != 378000 || got.Cards[0].Closes.String() != "2026-12-25" {
		t.Errorf("cards: %+v", got.Cards)
	}
	var outflows []string
	for _, o := range got.Outflows {
		outflows = append(outflows, o.Date.String()+" "+o.Name)
	}
	if want := []string{"2026-12-05 Aluguel", "2027-01-04 Cartão", "2027-01-05 Aluguel", "2027-01-10 Luz", "2027-02-01 Cartão"}; !slices.Equal(outflows, want) {
		t.Errorf("outflows %v, want %v", outflows, want)
	}
	if list := call[[]store.Transaction](c, http.StatusOK, "GET", "/api/transactions?cycle=2027-01", nil); len(list) != 7 || list[6].Date.String() != "2026-11-24" {
		t.Errorf("%d transactions in the cycle: %+v", len(list), list)
	}

	// The expense stops being the power bill, and counts as occasional.
	c.put(http.StatusOK, "/api/transactions/"+paid["id"].(uuid.UUID).String(), without(without(paid, "id"), "fixed_id"))
	if got := c.cycle("today=2026-12-23"); got.Totals.Fixed != 170000 || got.Totals.Occasional != 58000 {
		t.Errorf("without the link: %+v", got.Totals)
	}

	// Turning the page: it starts again, and what was left adds to what was saved.
	next := c.cycle("today=2026-12-25")
	if next.ID.String() != "2027-02" || next.Left != 480000-80000-170000-30000-7000 {
		t.Errorf("next cycle: %+v", next)
	}
	if seen := c.cycle("today=2026-12-23&id=2027-02"); seen.Current || seen.Left != next.Left || len(seen.Cards) != 0 || seen.DaysLeft != 0 {
		t.Errorf("looking ahead: %+v", seen)
	}
	past := call[[]store.PastCycle](c, http.StatusOK, "GET", "/api/cycles/past?today=2026-12-25", nil)
	if len(past) != 1 || past[0].ID.String() != "2027-01" || past[0].Left != 142000 || past[0].Saved != 222000 {
		t.Errorf("past: %+v", past)
	}

	// Changes count from their cycle on.
	c.put(noContent, "/api/cycles/2027-02/plan", fields{"income_cents": 500000, "save_cents": 0})
	c.put(noContent, "/api/fixed/"+rent, fields{"name": "Aluguel novo", "amount_cents": 160000, "estimated": false, "day": 5, "account_id": bank.ID, "from": "2027-02"})
	c.want(noContent, "DELETE", "/api/fixed/"+power+"?from=2027-02")
	if again := call[[]store.PastCycle](c, http.StatusOK, "GET", "/api/cycles/past?today=2026-12-25", nil); len(again) != 1 || again[0].Left != past[0].Left {
		t.Errorf("the past changed: %+v", again)
	}
	if got := c.cycle("today=2026-12-25"); got.Left != 500000-160000-30000-7000 || len(got.Fixed) != 1 {
		t.Errorf("after the changes: %+v", got)
	}
}

func TestStatementTeachesTheCycle(t *testing.T) {
	t.Parallel()
	c, _, db := twoUsers(t)
	c.account("credit_card", "Cartão")
	c.put(noContent, "/api/cycles/2027-01/plan", fields{"income_cents": 100, "save_cents": 0}) // December, while there is no card
	// A purchase of the day before the opening came in this invoice, as it happens in real life.
	file := strings.Replace(statementFile(t, "card.ofx"), "<DTPOSTED>20261124", "<DTPOSTED>20261123", 1)
	c.importFile(file)

	accounts := call[[]store.Account](c, http.StatusOK, "GET", "/api/accounts", nil)
	if accounts[0].DueDay == nil || *accounts[0].DueDay != 1 {
		t.Errorf("due day: %+v", accounts[0])
	}
	got := c.cycle("today=2026-12-23")
	if got.From.String() != "2026-11-24" || got.Closes.String() != "2026-12-25" || got.Plan == nil {
		t.Errorf("cycle: %+v", got)
	}
	// Everything in the file belongs to this invoice, and one instalment of each purchase.
	if list := call[[]store.Transaction](c, http.StatusOK, "GET", "/api/transactions?cycle=2027-01", nil); len(list) != 10 {
		t.Errorf("%d transactions in the cycle", len(list))
	}
	if got.Totals.Installments != 9999+18900 || got.Totals.Occasional != 8990+25000+875+3500+3500+5000-12000 {
		t.Errorf("totals: %+v", got.Totals)
	}
	for _, p := range call[[]store.Plan](c, http.StatusOK, "GET", "/api/plans?from=2026-11-24", nil) {
		for i, n := range p.Installments {
			if want := []string{"2027-01", "2027-02", "2027-03"}[i]; n.Cycle.String() != want {
				t.Errorf("%s %d is in %s, want %s", p.Description, n.Number, n.Cycle, want)
			}
		}
	}
	if next := c.cycle("today=2026-12-23&id=2027-02"); next.Totals.Installments != 9999+18900 {
		t.Errorf("next cycle: %+v", next.Totals)
	}
	if n := count(t, db, `SELECT count(*) FROM transactions WHERE expected AND date < '2026-12-25'`); n != 0 {
		t.Errorf("%d expected instalments before their invoice opens", n)
	}
}

func TestFixedExpenseIsRecognized(t *testing.T) {
	t.Parallel()
	c, _, _ := twoUsers(t)
	card := c.card(1, nil)
	bakery := c.fixed(card.ID, "Padaria", 9000, 20, "2027-01")
	software := c.fixed(card.ID, "Assinatura de trabalho", 20000, 18, "2027-01")
	old := with(purchase(card.ID, "2026-11-20", -20000, "Software *Exemplo"), "fixed_id", software) // the choice of last month
	c.want(http.StatusCreated, "POST", "/api/transactions", jsonBody(t, old))

	review := c.review(statementFile(t, "card.ofx"), "")
	if a, b, other := review.item(t, "Padaria Exemplo")["fixed_id"], review.item(t, "Software *Exemplo")["fixed_id"], review.item(t, "Loja Exemplo")["fixed_id"]; a != bakery || b != software || other != nil {
		t.Errorf("by name %v, by the last choice %v, instalment %v", a, b, other)
	}
	c.want(http.StatusCreated, "POST", "/api/imports", jsonBody(t, review.confirm()))
	got := c.cycle("today=2026-12-23")
	if got.Totals.Fixed != 8990+25000 {
		t.Errorf("totals: %+v", got.Totals)
	}
	suggest := func(day string) any {
		return call[fields](c, http.StatusOK, "GET", "/api/suggestion?description=padaria+exemplo&date="+day, nil)["fixed_id"]
	}
	if again, next := suggest("2026-12-23"), suggest("2026-12-26"); again != nil || next != bakery {
		t.Errorf("already paid: %v, next cycle: %v", again, next)
	}
}

func TestCalendarChanges(t *testing.T) {
	t.Parallel()
	c, _, _ := twoUsers(t)
	card := c.card(1, nil)
	path := "/api/accounts/" + card.ID.String() + "/card"
	c.put(noContent, "/api/cycles/2027-01/plan", fields{"income_cents": 100000, "save_cents": 0})
	rent := c.fixed(card.ID, "Aluguel", 5000, 5, "2027-01")
	c.want(http.StatusCreated, "POST", "/api/transactions", jsonBody(t, purchase(card.ID, "2026-12-24", -1000, "Loja")))

	c.put(noContent, "/api/cycles/2027-01/closing", fields{"closes": "2026-12-24"})
	if now, next := c.cycle("today=2026-12-23"), c.cycle("today=2026-12-24"); now.To.String() != "2026-12-23" || now.Totals.Occasional != 0 || next.ID.String() != "2027-02" || next.Totals.Occasional != 1000 {
		t.Errorf("after moving the closing: %+v and %+v", now, next)
	}
	for _, day := range []string{"2026-11-20", "2026-12-01", "2027-01-20", "2027-03-01"} {
		c.put(http.StatusConflict, "/api/cycles/2027-01/closing", fields{"closes": day})
	}

	// Another due day keeps the plan and the fixed expenses in the cycle that is going on.
	for _, due := range []any{20, 31, nil, 7, 1} {
		c.put(http.StatusOK, path, fields{"due_day": due, "limit_cents": nil})
		if got := c.cycle("today=2027-01-10"); got.Plan == nil || got.Totals.Fixed != 5000 || got.ByCard != (due != nil) {
			t.Errorf("due on %v: %+v", due, got)
		}
	}
	c.want(noContent, "DELETE", "/api/fixed/"+rent+"?from=2026-01")
	if got := c.cycle("today=2027-01-10"); len(got.Fixed) != 0 {
		t.Errorf("fixed after removing: %+v", got.Fixed)
	}
	if n := len(call[[]store.Transaction](c, http.StatusOK, "GET", "/api/transactions?from=2026-12-24&to=2026-12-24", nil)); n != 1 {
		t.Errorf("%d transactions by period", n)
	}
}

// Everything that an import teaches goes away with it, and nothing that the user decided.
func TestUndoForgetsTheInvoice(t *testing.T) {
	t.Parallel()
	for name, due := range map[string]any{"unknown due day": nil, "wrong due day": 20, "right due day": 1} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c, _, _ := twoUsers(t)
			card := c.card(due, 500000)
			start := c.cycle("today=2026-12-23").ID.String()
			c.put(noContent, "/api/cycles/"+start+"/plan", fields{"income_cents": 100000, "save_cents": 0})
			c.want(http.StatusCreated, "POST", "/api/plans", jsonBody(t, fields{
				"id": uuid.New(), "account_id": card.ID, "date": "2026-12-01", "total_cents": -90000, "description": "Tênis", "count": 3}))
			if due != nil {
				c.put(noContent, "/api/cycles/"+start+"/closing", fields{"closes": c.cycle("today=2026-12-23").Closes.AddDays(1)})
			}
			state := func() string {
				all, _ := json.Marshal([]any{c.cycle("today=2026-12-23"), c.cycle("today=2027-01-23"),
					call[[]store.Account](c, http.StatusOK, "GET", "/api/accounts", nil), call[[]store.Plan](c, http.StatusOK, "GET", "/api/plans?from=2026-11-24", nil)})
				return string(all)
			}
			before := state()
			id := c.importFile(statementFile(t, "card.ofx"))
			got := c.cycle("today=2026-12-23")
			if got.From.String() != "2026-11-24" || got.Closes.String() != "2026-12-25" || (due != 20 && got.Plan == nil) {
				t.Errorf("after importing: %+v", got)
			}
			if next := c.cycle("today=2026-12-25"); next.Closes.String() != "2027-01-25" || next.Totals.Installments != 9999+18900+30000 {
				t.Errorf("next cycle: %+v", next)
			}
			c.want(noContent, "DELETE", "/api/imports/"+id)
			if after := state(); after != before {
				t.Errorf("before %s\nafter  %s", before, after)
			}
		})
	}
}

func TestEndedExpenseDoesNotHoldTheAccount(t *testing.T) {
	t.Parallel()
	c, _, _ := twoUsers(t)
	bank, card := c.account("checking", "Conta"), c.card(1, nil)
	c.put(noContent, "/api/cycles/2027-01/plan", fields{"income_cents": 100000, "save_cents": 0})
	gym := c.fixed(bank.ID, "Academia", 9000, 5, "2027-01")
	c.want(noContent, "DELETE", "/api/fixed/"+gym+"?from=2027-02")
	c.fixed(card.ID, "Internet", 1000, 5, "2027-01")
	c.want(noContent, "DELETE", "/api/accounts/"+bank.ID.String())
	c.want(http.StatusConflict, "DELETE", "/api/accounts/"+card.ID.String())
	if past := call[[]store.PastCycle](c, http.StatusOK, "GET", "/api/cycles/past?today=2026-12-25", nil); len(past) != 1 || past[0].Left != 90000 {
		t.Errorf("the past changed: %+v", past)
	}
}

func TestInvalidBudgets(t *testing.T) {
	t.Parallel()
	c, _, _ := twoUsers(t)
	card, bank := c.card(1, 1000), c.account("checking", "Conta")
	path := "/api/accounts/" + card.ID.String() + "/card"
	valid := fields{"id": uuid.New(), "name": "Luz", "amount_cents": 100, "estimated": true, "day": 1, "account_id": bank.ID, "from": "2027-01"}
	for field, value := range map[string]any{"name": " ", "amount_cents": 0, "day": 32, "account_id": uuid.New(), "category_id": uuid.New()} {
		c.want(http.StatusUnprocessableEntity, "POST", "/api/fixed", jsonBody(t, with(valid, field, value)))
	}
	c.want(http.StatusBadRequest, "POST", "/api/fixed", jsonBody(t, with(valid, "from", "2027-13")))
	c.put(http.StatusNotFound, "/api/fixed/"+uuid.New().String(), without(valid, "id"))
	c.want(http.StatusNotFound, "DELETE", "/api/fixed/"+uuid.New().String()+"?from=2027-01")
	c.put(http.StatusUnprocessableEntity, path, fields{"due_day": 0, "limit_cents": nil})
	c.put(http.StatusUnprocessableEntity, path, fields{"due_day": 1, "limit_cents": 0})
	c.put(http.StatusUnprocessableEntity, "/api/accounts/"+bank.ID.String()+"/card", fields{"due_day": 1, "limit_cents": nil})
	c.put(http.StatusNotFound, "/api/accounts/"+uuid.New().String()+"/card", fields{"due_day": 1, "limit_cents": nil})
	c.put(http.StatusUnprocessableEntity, "/api/cycles/2027-01/plan", fields{"income_cents": -1, "save_cents": 0})
	c.put(http.StatusNotFound, "/api/cycles/1999-01/plan", fields{"income_cents": 1, "save_cents": 0})
	for _, query := range []string{"", "?today=x", "?today=0001-01-01", "?today=2026-12-01&id=2026"} {
		c.want(http.StatusUnprocessableEntity, "GET", "/api/cycle"+query)
	}
	c.want(http.StatusUnprocessableEntity, "POST", "/api/transactions", jsonBody(t, with(purchase(bank.ID, "2026-12-01", -1, "x"), "fixed_id", uuid.New())))

	c.want(noContent, "POST", "/api/fixed", jsonBody(t, valid))
	c.want(http.StatusConflict, "DELETE", "/api/accounts/"+bank.ID.String())
}

func TestBudgetsAreIsolated(t *testing.T) {
	t.Parallel()
	for name, onlyTheCode := range map[string]bool{"both barriers": false, "only the filter in the code": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ana, bia, db := twoUsers(t)
			tables := []string{"closings", "budgets", "fixed_expenses", "fixed_amounts"}
			if onlyTheCode {
				conn := connect(t, db.owner)
				for _, table := range append(slices.Clone(tables), "accounts", "categories", "transactions", "plans", "imports", "import_entries") {
					exec(t, conn, "ALTER TABLE "+table+" DISABLE ROW LEVEL SECURITY")
				}
			}
			card := ana.card(1, 500000)
			ana.put(noContent, "/api/cycles/2027-01/plan", fields{"income_cents": 480000, "save_cents": 0})
			ana.put(noContent, "/api/cycles/2027-01/closing", fields{"closes": "2026-12-23"})
			rent := ana.fixed(card.ID, "Aluguel", 5000, 5, "2027-01")
			ana.want(http.StatusCreated, "POST", "/api/transactions", jsonBody(t, with(purchase(card.ID, "2026-12-05", -6000, "Aluguel"), "fixed_id", rent)))
			before := ana.cycle("today=2026-12-20")

			if got := bia.cycle("today=2026-12-20"); got.ByCard || got.Plan != nil || len(got.Fixed) != 0 || got.Totals.Fixed != 0 || got.Totals.Occasional != 0 {
				t.Errorf("Bia sees %+v", got)
			}
			own := bia.account("checking", "Conta")
			change := fields{"name": "Bia", "amount_cents": 1, "estimated": false, "day": 1, "account_id": own.ID, "from": "2027-01"}
			bia.put(http.StatusNotFound, "/api/fixed/"+rent, change)
			bia.want(http.StatusNotFound, "DELETE", "/api/fixed/"+rent+"?from=2027-01")
			bia.put(http.StatusNotFound, "/api/accounts/"+card.ID.String()+"/card", fields{"due_day": 9, "limit_cents": nil})
			bia.put(http.StatusConflict, "/api/cycles/2027-01/closing", fields{"closes": "2026-12-20"})
			bia.put(noContent, "/api/cycles/2027-01/plan", fields{"income_cents": 1, "save_cents": 0})
			bia.want(http.StatusUnprocessableEntity, "POST", "/api/transactions", jsonBody(t, with(purchase(own.ID, "2026-12-01", -1, "x"), "fixed_id", rent)))
			bia.want(http.StatusUnprocessableEntity, "POST", "/api/fixed", jsonBody(t, with(with(change, "id", uuid.New()), "account_id", card.ID)))
			if got := call[fields](bia, http.StatusOK, "GET", "/api/suggestion?description=aluguel&date=2026-12-26", nil); got["fixed_id"] != nil {
				t.Errorf("Bia is offered %v", got)
			}
			after, _ := json.Marshal(ana.cycle("today=2026-12-20"))
			if want, _ := json.Marshal(before); string(after) != string(want) {
				t.Errorf("Bia changed the cycle of Ana\nbefore %s\nafter  %s", want, after)
			}
			if !onlyTheCode {
				for _, table := range tables {
					seesOnlyOwnRows(t, connect(t, db.app), ana.user().ID, table, "user_id")
				}
			}
		})
	}
}

// Statements imported before the cycles existed have to count in the right ones.
func TestMigrationOfOldImports(t *testing.T) {
	t.Parallel()
	db := emptyDatabase(t)
	conn := connect(t, db.owner)
	must(t, pgx.BeginFunc(t.Context(), conn, func(tx pgx.Tx) error {
		if _, err := tx.Exec(t.Context(), `CREATE TABLE schema_migrations (name text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())`); err != nil {
			return err
		}
		for _, name := range []string{"0001_access.sql", "0002_users.sql", "0003_ledger.sql", "0004_imports.sql"} {
			sql, err := os.ReadFile("../../internal/store/migrations/" + name)
			must(t, err)
			if _, err := tx.Exec(t.Context(), string(sql)); err != nil {
				return err
			}
			if _, err := tx.Exec(t.Context(), `INSERT INTO schema_migrations (name) VALUES ($1)`, "migrations/"+name); err != nil {
				return err
			}
		}
		// What the previous version wrote: the instalments to come one month after the other.
		_, err := tx.Exec(t.Context(), `
			SELECT auth_sign_in('test', 'ana', 'ana');
			INSERT INTO accounts (user_id, kind, name) SELECT id, 'credit_card', 'Cartão' FROM users;
			INSERT INTO imports (id, user_id, account_id, date_from, date_to) SELECT uuidv7(), user_id, id, '2026-11-24', '2026-12-25' FROM accounts;
			INSERT INTO plans (user_id, account_id, import_id, description, store, count) SELECT user_id, account_id, id, 'Loja', 'loja', 4 FROM imports;
			INSERT INTO transactions (id, user_id, account_id, date, amount_cents, description, plan_id, installment, expected)
			SELECT uuidv7(), user_id, account_id, day, -100, 'Loja', id, n, n > 2
			FROM plans, (VALUES (2, date '2026-11-24'), (3, date '2026-12-24'), (4, date '2027-01-24')) x (n, day);
			INSERT INTO plans (user_id, account_id, description, store, count) SELECT user_id, id, 'Mão', 'mao', 3 FROM accounts;
			INSERT INTO transactions (id, user_id, account_id, date, amount_cents, description, plan_id, installment, expected)
			SELECT uuidv7(), user_id, account_id, day, -100, 'Mão', id, n, n > 1
			FROM plans, (VALUES (1, date '2027-01-24'), (2, date '2027-02-24'), (3, date '2027-03-24')) x (n, day) WHERE description = 'Mão';
			INSERT INTO transactions (id, user_id, account_id, date, amount_cents, description) SELECT uuidv7(), user_id, id, '2026-11-23', -7, 'Atrasada' FROM accounts;
			INSERT INTO import_entries (user_id, account_id, key, import_id, action, transaction_id)
			SELECT t.user_id, t.account_id, encode(sha256(t.id::text::bytea), 'hex'), i.id, 'create', t.id FROM transactions t, imports i WHERE NOT expected AND description <> 'Mão'`)
		return err
	}))
	_, err := store.Migrate(t.Context(), db.owner)
	must(t, err)

	rows, err := connect(t, db.admin).Query(t.Context(), `SELECT description || ' ' || coalesce(installment, 0) || ' ' || coalesce(cycle::text, 'by date') || ' ' || date FROM transactions ORDER BY 1`)
	must(t, err)
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	must(t, err)
	if want := []string{"Atrasada 0 2027-01-01 2026-11-23", "Loja 2 2027-01-01 2026-11-24", "Loja 3 2027-02-01 2026-12-25", "Loja 4 2027-03-01 2027-01-25",
		"Mão 1 by date 2027-01-24", "Mão 2 2027-03-01 2027-02-24", "Mão 3 2027-04-01 2027-03-24"}; !slices.Equal(got, want) {
		t.Errorf("placed %q, want %q", got, want)
	}
	if n := count(t, db, `SELECT (SELECT due_day FROM accounts) * 10 + (SELECT count(*) FROM closings WHERE (cycle, closes_on) IN (('2026-12-01', '2026-11-24'), ('2027-01-01', '2026-12-25')))`); n != 12 {
		t.Errorf("due day and closings: %d", n)
	}
	s := open(t, db.app)
	session := signIn(t, s, "ana")
	today, err := date.Parse("2026-12-23")
	must(t, err)
	cycle, err := s.Cycle(t.Context(), session.UserID, today, nil)
	must(t, err)
	if cycle.Totals.Installments != 100 || cycle.Totals.Occasional != 7 {
		t.Errorf("totals: %+v", cycle.Totals)
	}
}
