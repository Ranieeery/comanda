package integration

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Ranieeery/comanda/internal/store"
)

const now = "2026-12-23"

func (c *client) invite(p store.Person) string {
	c.t.Helper()
	return *call[store.Link](c, http.StatusCreated, "POST", "/api/people/"+p.ID.String()+"/invitation", nil).Code
}

func (c *client) accept(status int, code string, counts bool, today string) uuid.UUID {
	c.t.Helper()
	body := fields{"code": code, "counts": counts, "hides": false, "today": today}
	if status != http.StatusCreated {
		c.want(status, "POST", "/api/invitations/accept", jsonBody(c.t, body))
		return uuid.UUID{}
	}
	return call[struct{ ID uuid.UUID }](c, status, "POST", "/api/invitations/accept", body).ID
}

func (c *client) owed(today string) []store.Owed {
	c.t.Helper()
	return call[[]store.Owed](c, http.StatusOK, "GET", "/api/owed?today="+today, nil)
}

// lender has a card with a dinner of R$ 100, of which R$ 30 are of Bia and R$ 20 of Léo.
func lender(t *testing.T, c *client) (card store.Account, bia store.Person, dinner fields) {
	t.Helper()
	card = c.card(1, 500000)
	bia = c.person("Bia do trabalho")
	leo := c.person("Léo")
	return card, bia, c.post("/api/transactions", with(purchase(card.ID, "2026-12-10", -10000, "Jantar"), "shares", []fields{share(bia, 3000), share(leo, 2000)}))
}

func TestBothSidesSeeTheTab(t *testing.T) {
	t.Parallel()
	all, db := users(t, "ana", "bia", "caio")
	ana, bia, caio := all[0], all[1], all[2]
	card, person, _ := lender(t, ana)
	bank := ana.account("checking", "Conta")
	ana.post("/api/plans", fields{"id": uuid.New(), "account_id": card.ID, "date": "2026-12-01", "total_cents": -9000, "description": "Fone", "count": 3,
		"shares": []fields{share(person, 9000)}})
	ana.post("/api/transactions", with(with(purchase(bank.ID, "2026-12-15", 1000, "Pix"), "kind", "repayment"), "person_id", person.ID))
	path := "/api/people/" + person.ID.String()

	first := ana.invite(person)
	code := ana.invite(person) // the first one no longer works
	if l := ana.tab(person, now).Person.Link; l == nil || *l.Code != code || l.Name != nil {
		t.Errorf("the invitation: %+v", l)
	}
	typed := strings.ToLower(" " + code[:4] + "-" + code[4:])
	preview := func(c *client, status int, code string) (name string) {
		t.Helper()
		body := fields{"code": code}
		if status != http.StatusOK {
			c.want(status, "POST", "/api/invitations/preview", jsonBody(t, body))
			return ""
		}
		return call[struct{ Name string }](c, status, "POST", "/api/invitations/preview", body).Name
	}
	preview(bia, http.StatusNotFound, first)
	preview(ana, http.StatusConflict, code)
	if name := preview(bia, http.StatusOK, typed); name != "ana" {
		t.Errorf("who invites: %q", name)
	}
	if got := bia.owed(now); len(got) != 0 {
		t.Errorf("before accepting, Bia sees %+v", got)
	}
	ana.accept(http.StatusNotFound, code, false, now) // her own
	id := bia.accept(http.StatusCreated, typed, false, now)
	if again := bia.accept(http.StatusCreated, code, false, now); again != id {
		t.Errorf("accepting again gave %v, not %v", again, id)
	}
	caio.accept(http.StatusNotFound, code, false, now)
	preview(caio, http.StatusNotFound, code)
	ana.want(http.StatusConflict, "POST", path+"/invitation")
	if l := ana.tab(person, now).Person.Link; l == nil || l.Name == nil || *l.Name != "bia" || l.Code != nil || l.Claim != nil {
		t.Errorf("the link, for Ana: %+v", l)
	}

	res := bia.do("GET", "/api/owed/"+id.String()+"?today="+now)
	raw, err := io.ReadAll(res.Body)
	must(t, err)
	var got store.OwedTab
	must(t, json.Unmarshal(raw, &got))
	if got.Tab.Name != "ana" || got.Tab.OwedCents != 5000 || got.Tab.News || got.Tab.Counts || len(got.Tab.Next) != 2 || got.Tab.Due.String() != "2027-01-04" {
		t.Errorf("the tab of Bia: %+v", got.Tab)
	}
	var sum int64
	for _, i := range got.Items {
		sum += *i.AmountCents
	}
	if len(got.Items) != 3 || sum != got.Tab.OwedCents || !got.Items[0].Payment || got.Items[1].Description != "Jantar" || got.Items[2].Installment.Count != 3 {
		t.Errorf("the items add up to %d: %+v", sum, got.Items)
	}
	for _, secret := range []string{"Léo", "Bia do trabalho", "10000", "2000", "Cartão", card.ID.String(), person.ID.String(), ana.user().ID.String()} {
		if strings.Contains(string(raw), secret) {
			t.Errorf("Bia sees %q in %s", secret, raw)
		}
	}
	if got := caio.owed(now); len(got) != 0 {
		t.Errorf("Caio sees %+v", got)
	}

	// Something new, until she looks. Correcting something old is not new.
	old := ana.transactions("2026-12-10", "2026-12-10")[0]
	ana.put(http.StatusOK, "/api/transactions/"+old.ID.String(), without(with(purchase(card.ID, "2026-12-10", -12000, "Jantar"), "category_id", old.CategoryID), "id"))
	if got := bia.owed(now)[0]; got.News || got.OwedCents != 5600 {
		t.Errorf("after a correction: %+v", got)
	}
	ana.post("/api/transactions", with(purchase(card.ID, "2026-12-20", -700, "Pão"), "shares", []fields{share(person, 700)}))
	if got := bia.owed(now)[0]; !got.News || got.OwedCents != 6300 {
		t.Errorf("after a purchase: %+v", got)
	}
	bia.want(noContent, "PUT", "/api/owed/"+id.String()+"/seen")
	if got := bia.owed(now)[0]; got.News {
		t.Error("it is still new after she looked")
	}

	// A second tab of the same person would be confusing.
	other := ana.invite(ana.person("Bia de casa"))
	bia.accept(http.StatusConflict, other, false, now)
	exec(t, connect(t, db.admin), `UPDATE links SET code_until = now() - interval '1 second' WHERE friend_id IS NULL`)
	caio.accept(http.StatusNotFound, other, false, now)

	ana.want(noContent, "DELETE", path+"/link")
	ana.want(http.StatusNotFound, "DELETE", path+"/link")
	bia.want(http.StatusNotFound, "GET", "/api/owed/"+id.String()+"?today="+now)
	if tab := ana.tab(person, now); tab.Person.Link != nil || tab.Person.OwedCents != 6300 {
		t.Errorf("the tab of Ana after ending the link: %+v", tab.Person)
	}
	bia.accept(http.StatusNotFound, code, false, now)
}

func TestWhatIsOwedCountsOnlyIfThePersonWants(t *testing.T) {
	t.Parallel()
	ana, bia, _ := twoUsers(t)
	card, person, _ := lender(t, ana)
	leo := ana.person("Outra pessoa")
	ana.post("/api/transactions", with(purchase(card.ID, "2026-11-28", -9000, "Cinema"), "shares", []fields{share(person, 4000)}))
	ana.post("/api/transactions", with(purchase(card.ID, "2026-12-12", -500, "Só de outra"), "shares", []fields{share(leo, 500)}))
	bia.card(8, 100000) // from 1 December to the last day
	for _, cycle := range []string{"2026-12", "2027-01"} {
		bia.put(noContent, "/api/cycles/"+cycle+"/plan", fields{"income_cents": 100000, "save_cents": 0})
	}
	state := func(what string, day string, left, tabs int64) {
		t.Helper()
		got := bia.cycle("today=" + day)
		if got.Left != left || got.Totals.Tabs != tabs || got.Totals.Occasional != 0 {
			t.Errorf("%s: left %d, %+v", what, got.Left, got.Totals)
		}
	}
	november := func(what string, left int64) {
		t.Helper()
		past := call[[]store.PastCycle](bia, http.StatusOK, "GET", "/api/cycles/past?today="+now, nil)
		if len(past) != 1 || past[0].Left != left {
			t.Errorf("%s, the cycle before: %+v", what, past)
		}
	}
	count := func(id uuid.UUID, counts bool, day string) {
		t.Helper()
		bia.put(noContent, "/api/owed/"+id.String(), fields{"counts": counts, "today": day})
	}

	id := bia.accept(http.StatusCreated, ana.invite(person), false, now)
	state("only following", now, 100000, 0)
	count(id, true, now)
	state("counting", now, 97000, 3000)
	november("counting only from now on", 100000)
	refund := with(with(purchase(card.ID, "2026-12-15", 1000, "Estorno"), "kind", "refund"), "shares", []fields{share(person, 1000)})
	ana.post("/api/transactions", refund)
	state("a refund gives back", now, 98000, 2000)
	count(id, false, now)
	state("changed her mind", now, 100000, 0)

	// It counted in November, and stops in December.
	count(id, true, "2026-11-20")
	november("counting since then", 96000)
	count(id, false, now)
	november("stopping does not touch it", 96000)
	state("stopped", now, 100000, 0)
	count(id, true, now)

	// What already counted stays when the link ends, and does not count twice when it comes back.
	bia.want(noContent, "DELETE", "/api/owed/"+id.String())
	state("after leaving", now, 98000, 2000)
	november("after leaving", 96000)
	ana.post("/api/transactions", with(purchase(card.ID, "2026-12-16", -100, "Depois"), "shares", []fields{share(person, 100)}))
	state("what came later does not count", now, 98000, 2000)
	id = bia.accept(http.StatusCreated, ana.invite(person), true, now)
	state("linked again", now, 97900, 2100)
	november("linked again", 96000)

	// Ana starts over, and then leaves the app.
	ana.want(noContent, "DELETE", "/api/records")
	state("Ana cleared her records", now, 97900, 2100)
	november("Ana cleared her records", 96000)
	if got := bia.owed(now); len(got) != 1 || got[0].OwedCents != 0 || !got[0].Counts {
		t.Errorf("the empty tab: %+v", got)
	}
	ana.want(noContent, "DELETE", "/api/me")
	state("Ana left", now, 97900, 2100)
	november("Ana left", 96000)
	if got := bia.owed(now); len(got) != 0 {
		t.Errorf("tabs of who left: %+v", got)
	}
	bia.want(noContent, "DELETE", "/api/records")
	state("Bia cleared hers", now, 100000, 0)
}

func TestPaymentOnlyEntersWhenConfirmed(t *testing.T) {
	t.Parallel()
	ana, bia, db := twoUsers(t)
	_, person, _ := lender(t, ana)
	bank := ana.account("checking", "Conta")
	id := bia.accept(http.StatusCreated, ana.invite(person), false, now)
	mine, hers := "/api/owed/"+id.String()+"/claim", "/api/people/"+person.ID.String()+"/claim"
	claim := func(cents int, day string) fields {
		t.Helper()
		body := fields{"id": uuid.New(), "amount_cents": cents, "date": day}
		bia.put(noContent, mine, body)
		return body
	}
	answer := func(claim fields, received bool, account, transaction any) fields {
		return fields{"id": claim["id"], "received": received, "account_id": account, "transaction_id": transaction, "description": "Pagamento de Bia"}
	}
	owes := func(what string, cents int64, waiting, refused bool) {
		t.Helper()
		got, seen := bia.owed(now)[0], ana.tab(person, now).Person
		if got.OwedCents != cents || seen.OwedCents != cents || (got.Claim != nil) != waiting || (seen.Link.Claim != nil) != waiting {
			t.Fatalf("%s: Bia sees %+v, Ana sees %+v", what, got, seen)
		}
		if waiting && (got.Claim.Refused != refused || seen.Link.Claim.Refused != refused) {
			t.Errorf("%s: refused is %v", what, got.Claim.Refused)
		}
	}

	c := claim(2000, now)
	owes("said that she paid", 3000, true, false)
	if m := ana.tab(person, now).Person.Link.Claim.Match; m != nil {
		t.Errorf("found %+v in an empty account", m)
	}
	ana.put(noContent, hers, answer(c, false, nil, nil))
	owes("not found", 3000, true, true)
	old := c
	c = claim(1000, now) // she corrects it
	owes("said again", 3000, true, false)
	ana.put(http.StatusConflict, hers, answer(old, true, bank.ID, nil))
	ana.put(http.StatusUnprocessableEntity, hers, answer(c, true, nil, nil))
	ana.put(http.StatusUnprocessableEntity, hers, answer(c, true, uuid.New(), nil))
	owes("after what was refused", 3000, true, false)
	ana.put(noContent, hers, answer(c, true, bank.ID, nil))
	ana.put(noContent, hers, answer(c, true, bank.ID, nil)) // the answer was lost
	owes("confirmed", 2000, false, false)
	bia.put(noContent, mine, c) // a slow phone sends it again
	owes("sent late", 2000, false, false)
	if n := count(t, db, `SELECT count(*) FROM transactions WHERE kind = 'repayment'`); n != 1 {
		t.Errorf("%d payments", n)
	}

	// The same amount again is another payment, and this one came in the statement.
	c = claim(1000, now)
	if m := ana.tab(person, now).Person.Link.Claim.Match; m != nil {
		t.Errorf("the payment of before matches: %+v", m)
	}
	pix := ana.post("/api/transactions", purchase(bank.ID, "2026-12-24", 1000, "Transferência recebida"))
	other := ana.post("/api/transactions", purchase(bank.ID, "2026-12-24", 900, "Outra"))
	m := ana.tab(person, now).Person.Link.Claim.Match
	if m == nil || m.TransactionID != pix["id"].(uuid.UUID) {
		t.Fatalf("the statement has it, and got %+v", m)
	}
	ana.put(http.StatusConflict, hers, answer(c, true, nil, other["id"])) // another amount
	ana.put(noContent, hers, answer(c, true, nil, m.TransactionID))
	owes("confirmed with the statement", 1000, false, false)
	if n := count(t, db, `SELECT count(*) FROM transactions WHERE kind = 'repayment'`); n != 2 {
		t.Errorf("%d payments", n)
	}

	claim(500, now)
	bia.want(noContent, "DELETE", mine)
	owes("gave up", 1000, false, false)
	for _, bad := range []fields{{"id": uuid.New(), "amount_cents": 0, "date": now}, {"id": uuid.New(), "amount_cents": 1, "date": "1999-01-01"}, {"amount_cents": 1, "date": now}} {
		bia.put(http.StatusUnprocessableEntity, mine, bad)
	}
}

func TestAmountsHideUntilTheInvoiceCloses(t *testing.T) {
	t.Parallel()
	ana, bia, _ := twoUsers(t)
	card, person, _ := lender(t, ana) // R$ 30, in the invoice that closes on the 25th
	bank := ana.account("checking", "Conta")
	bia.account("checking", "Conta")
	bia.put(noContent, "/api/cycles/2027-01/plan", fields{"income_cents": 100000, "save_cents": 0})
	ana.post("/api/transactions", with(purchase(card.ID, "2026-11-10", -4000, "Cinema"), "shares", []fields{share(person, 4000)}))
	ana.post("/api/transactions", with(with(purchase(bank.ID, "2026-12-04", 4000, "Pix"), "kind", "repayment"), "person_id", person.ID))
	ana.post("/api/plans", fields{"id": uuid.New(), "account_id": card.ID, "date": "2026-12-11", "total_cents": -2100, "description": "Fone", "count": 3,
		"shares": []fields{share(person, 2100)}})
	// Without the choice, as an older version of the app does.
	id := call[struct{ ID uuid.UUID }](bia, http.StatusCreated, "POST", "/api/invitations/accept", fields{"code": ana.invite(person), "counts": true, "today": now}).ID
	mine, hers := "/api/owed/"+id.String(), "/api/people/"+person.ID.String()

	see := func(what, day string, owes int64, showsOn string, hidden int) (raw string) {
		t.Helper()
		res := bia.do("GET", mine+"?today="+day)
		body, err := io.ReadAll(res.Body)
		must(t, err)
		var got store.OwedTab
		must(t, json.Unmarshal(body, &got))
		on, n := "", 0
		if got.Tab.ShowsOn != nil {
			on = got.Tab.ShowsOn.String()
		}
		for _, i := range got.Items {
			if i.AmountCents == nil {
				n++
			}
		}
		if got.Tab.OwedCents != owes || on != showsOn || n != hidden || got.Tab.Hidden != (hidden > 0) {
			t.Errorf("%s: %d hidden, %s", what, n, body)
		}
		return string(body)
	}
	told := func(what string, hides bool) {
		t.Helper()
		if l := ana.tab(person, now).Person.Link; l.Hides != hides || (l.ShowsOn != nil) != hides {
			t.Errorf("%s, Ana knows %+v", what, l)
		}
	}

	raw := see("never asked", now, 0, "2026-12-25", 2)
	if !strings.Contains(raw, `"hides":null`) || strings.Contains(raw, "3000") || strings.Contains(raw, "700") {
		t.Errorf("before the choice: %s", raw)
	}
	told("before the choice", false)
	if got := ana.tab(person, now).Person; got.OwedCents != 3700 {
		t.Errorf("Ana sees %d", got.OwedCents)
	}
	bia.put(http.StatusUnprocessableEntity, mine+"/hiding", fields{})
	bia.put(noContent, mine+"/hiding", fields{"hides": true})
	see("chose to hide", now, 0, "2026-12-25", 2)
	told("chose to hide", true)
	if got := bia.cycle("today=" + now); got.Totals.Tabs != 3700 {
		t.Errorf("what is hidden still counts: %+v", got.Totals)
	}

	// The next day the invoice is closed, and what comes later waits for the next one.
	if raw = see("closed", "2026-12-25", 3700, "2027-01-25", 1); !strings.Contains(raw, `"due":"2027-01-04"`) {
		t.Errorf("closed: %s", raw)
	}

	// Ana tells before that. The instalments of the next cycles are still for later.
	ana.put(noContent, hers+"/shown", fields{"today": now})
	see("told", now, 3700, "", 0)
	told("told", false)
	ana.post("/api/transactions", with(purchase(card.ID, "2026-12-20", -500, "Pão"), "shares", []fields{share(person, 500)}))
	see("something new", now, 3700, "2026-12-25", 1)
	told("something new", true)

	// A payment in advance is not hidden, because it is of who paid.
	ana.post("/api/transactions", with(with(purchase(bank.ID, "2026-12-22", 1000, "Pix"), "kind", "repayment"), "person_id", person.ID))
	see("paid a part", now, 2700, "2026-12-25", 1)

	bia.put(noContent, mine+"/hiding", fields{"hides": false})
	see("chose to see", now, 3200, "", 0)
	told("chose to see", false)
}

func TestLinksAreIsolated(t *testing.T) {
	t.Parallel()
	for name, onlyTheCode := range map[string]bool{"both barriers": false, "only the filter in the code": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			all, db := users(t, "ana", "bia", "caio")
			ana, bia, caio := all[0], all[1], all[2]
			if onlyTheCode {
				conn := connect(t, db.owner)
				for _, table := range []string{"links", "link_counting", "kept_debts", "people", "shares", "transactions", "accounts"} {
					exec(t, conn, "ALTER TABLE "+table+" DISABLE ROW LEVEL SECURITY")
				}
			}
			_, person, _ := lender(t, ana)
			id := bia.accept(http.StatusCreated, ana.invite(person), true, now)
			before, _ := json.Marshal(ana.tab(person, now))

			// Bia only reaches the tab by the link, and Caio by no way.
			hers, mine := "/api/people/"+person.ID.String(), "/api/owed/"+id.String()
			answer := fields{"id": uuid.New(), "received": false, "account_id": nil, "transaction_id": nil, "description": ""}
			for _, c := range []*client{bia, caio} {
				c.want(http.StatusNotFound, "GET", hers+"?today="+now)
				c.want(http.StatusNotFound, "POST", hers+"/invitation")
				c.want(http.StatusNotFound, "DELETE", hers+"/link")
				c.put(http.StatusNotFound, hers+"/shown", fields{"today": now})
				c.put(http.StatusNotFound, hers+"/claim", answer)
			}
			for _, c := range []*client{ana, caio} {
				c.want(http.StatusNotFound, "GET", mine+"?today="+now)
				c.want(http.StatusNotFound, "DELETE", mine)
				c.want(http.StatusNotFound, "PUT", mine+"/seen")
				c.put(http.StatusNotFound, mine, fields{"counts": false, "today": now})
				c.put(http.StatusNotFound, mine+"/hiding", fields{"hides": true})
				c.put(http.StatusNotFound, mine+"/claim", fields{"id": uuid.New(), "amount_cents": 1, "date": now})
				c.want(http.StatusNotFound, "DELETE", mine+"/claim")
			}
			if got := caio.cycle("today=" + now); got.Totals.Tabs != 0 {
				t.Errorf("Caio counts %d", got.Totals.Tabs)
			}
			if after, _ := json.Marshal(ana.tab(person, now)); string(after) != string(before) {
				t.Errorf("the tab changed\nbefore %s\nafter  %s", before, after)
			}
			if onlyTheCode {
				return
			}

			// Without the filter in the code, each one still has only what is theirs.
			conn := connect(t, db.app)
			see := func(c *client, sql string) (n int) {
				t.Helper()
				asUser(t, conn, c.user().ID, func(tx pgx.Tx) { must(t, tx.QueryRow(t.Context(), sql).Scan(&n)) })
				return n
			}
			for sql, want := range map[string][3]int{
				`SELECT count(*) FROM links`:                      {1, 1, 0},
				`SELECT count(*) FROM link_counting`:              {0, 1, 0},
				`SELECT count(*) FROM people`:                     {2, 0, 0},
				`SELECT count(*) FROM shares`:                     {2, 0, 0},
				`SELECT count(*) FROM linked_debts('2000-01-01')`: {0, 1, 0},
			} {
				if got := [3]int{see(ana, sql), see(bia, sql), see(caio, sql)}; got != want {
					t.Errorf("%s: Ana, Bia and Caio see %v, want %v", sql, got, want)
				}
			}
			asUser(t, conn, caio.user().ID, func(tx pgx.Tx) {
				_, err := tx.Exec(t.Context(), `SELECT keep_debts($1)`, id) // does nothing for who is not in the link
				must(t, err)
			})
			if n := count(t, db, `SELECT count(*) FROM kept_debts`); n != 0 {
				t.Errorf("Caio left %d rows", n)
			}
			for what, sql := range map[string]string{
				"open the tab of Ana":   `INSERT INTO links (user_id, person_id, owner_name, code, code_until) VALUES ('` + ana.user().ID.String() + `', '` + person.ID.String() + `', 'x', 'AAAAAAAA', now())`,
				"choose the friend":     `UPDATE links SET friend_id = app_user_id()`,
				"point to another tab":  `UPDATE links SET person_id = gen_random_uuid()`,
				"read what all count":   `SELECT * FROM counted_debts`,
				"write what was kept":   `INSERT INTO kept_debts (user_id, owner_id, date, amount_cents) VALUES (app_user_id(), app_user_id(), now(), 1)`,
				"see without a session": `SELECT 1/count(*) FROM links`,
			} {
				tx, err := conn.Begin(t.Context())
				must(t, err)
				if what != "see without a session" {
					_, err = tx.Exec(t.Context(), `SELECT set_config('app.user_id', $1, true)`, bia.user().ID.String())
					must(t, err)
				}
				_, err = tx.Exec(t.Context(), sql)
				if pgErr, ok := errors.AsType[*pgconn.PgError](err); !ok || (pgErr.Code != "42501" && pgErr.Code != "22012") {
					t.Errorf("%s: got %v", what, err)
				}
				must(t, tx.Rollback(t.Context()))
			}
		})
	}
}
