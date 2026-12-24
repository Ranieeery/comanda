package integration

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/Ranieeery/comanda/internal/store"
)

func (c *client) goals(today string) store.Goals {
	c.t.Helper()
	return call[store.Goals](c, http.StatusOK, "GET", "/api/goals?today="+today, nil)
}

func (c *client) goal(name string, target, start int, due any) uuid.UUID {
	c.t.Helper()
	id := uuid.New()
	body := jsonBody(c.t, fields{"id": id, "name": name, "icon": "plane", "target_cents": target, "due": due, "start_cents": start})
	c.want(noContent, "POST", "/api/goals", body)
	c.want(noContent, "POST", "/api/goals", body) // sent twice
	return id
}

func (c *client) move(status int, today string, moves ...fields) (body fields) {
	c.t.Helper()
	body = fields{"id": uuid.New(), "today": today, "moves": moves}
	c.want(status, "POST", "/api/goals/moves", jsonBody(c.t, body))
	return body
}

func to(goal uuid.UUID, cents int) fields { return fields{"goal_id": goal, "amount_cents": cents} }

// saver has a cycle that ended with R$ 950 saved: R$ 800 of the plan, and R$ 150 that were left.
func saver(t *testing.T) (c *client, card store.Account, old fields) {
	c, _, _ = twoUsers(t)
	card = c.card(1, 500000)
	c.put(noContent, "/api/cycles/2027-01/plan", fields{"income_cents": 480000, "save_cents": 80000})
	return c, card, c.post("/api/transactions", purchase(card.ID, "2026-12-10", -385000, "Loja"))
}

const turned = "2026-12-25" // the first day of the next cycle

func TestMoneyOnlyGoesToAGoalWhenConfirmed(t *testing.T) {
	t.Parallel()
	c, _, old := saver(t)
	if got := c.goals("2026-12-24"); got.FreeCents != 0 || got.Closed != nil || len(got.Goals) != 0 {
		t.Errorf("before the cycle ends: %+v", got)
	}
	trip := c.goal("Viagem", 360000, 40000, "2027-07")
	pc := c.goal("Notebook", 450000, 0, nil)
	got := c.goals(turned)
	if got.FreeCents != 95000 || got.Closed == nil || got.Closed.SaveCents != 80000 || got.Closed.LeftCents != 15000 || got.Closed.Seen || got.Cycle.String() != "2027-02" {
		t.Fatalf("creating goals moved money: %+v", got)
	}
	if len(got.Goals) != 2 || got.Goals[0].Name != "Viagem" || got.Goals[0].SavedCents != 40000 || got.Goals[0].Due.String() != "2027-07" || got.Goals[1].Due != nil {
		t.Fatalf("goals: %+v", got.Goals)
	}

	once := c.move(noContent, turned, to(trip, 50000), to(pc, 20000))
	c.want(noContent, "POST", "/api/goals/moves", jsonBody(t, once)) // the answer was lost
	state := func(what string, free, first, second int64) {
		t.Helper()
		got := c.goals(turned)
		if got.FreeCents != free || got.Goals[0].SavedCents != first || got.Goals[1].SavedCents != second {
			t.Errorf("%s: free %d, trip %d, notebook %d", what, got.FreeCents, got.Goals[0].SavedCents, got.Goals[1].SavedCents)
		}
	}
	state("after confirming", 25000, 90000, 20000)
	if got := c.goals(turned); !got.Closed.Seen || len(got.Goals[0].Cycles) != 1 || got.Goals[0].Cycles[0].AmountCents != 50000 || got.Goals[0].Cycles[0].Cycle.String() != "2027-02" {
		t.Errorf("after confirming: %+v %+v", got.Closed, got.Goals[0].Cycles)
	}
	c.move(http.StatusConflict, turned, to(trip, 20000), to(pc, 5001)) // more than there is, so neither
	c.move(http.StatusConflict, turned, to(pc, -20001))
	c.move(http.StatusUnprocessableEntity, turned, to(trip, 10), to(uuid.New(), 10))
	state("after what was refused", 25000, 90000, 20000)
	c.move(noContent, turned, to(pc, -20000), to(trip, 45000)) // from one to another, and all of the rest
	state("after moving between goals", 0, 135000, 0)

	// The past is corrected: R$ 100 more were spent, and there was no such money any more.
	c.put(http.StatusOK, "/api/transactions/"+old["id"].(uuid.UUID).String(), with(without(old, "id"), "amount_cents", -395000))
	state("after correcting the past", -10000, 135000, 0)
	c.move(http.StatusConflict, turned, to(pc, 1))
	c.move(noContent, turned, to(trip, -10000))
	state("after choosing where to take it from", 0, 125000, 0)

	c.want(noContent, "PUT", "/api/goals/"+trip.String(), jsonBody(t, fields{"name": "Praia", "icon": "car", "target_cents": 1, "due": nil, "start_cents": 0}))
	if got := c.goals(turned).Goals[0]; got.Name != "Praia" || got.SavedCents != 85000 || got.Due != nil {
		t.Errorf("edited: %+v", got)
	}
}

func TestLeavingWithoutAGoal(t *testing.T) {
	t.Parallel()
	c, _, _ := saver(t)
	c.want(noContent, "PUT", "/api/goals/seen", jsonBody(t, fields{"cycle": "2027-01"}))
	if got := c.goals(turned); !got.Closed.Seen || got.FreeCents != 95000 {
		t.Errorf("left without a goal: %+v", got)
	}
	c.want(noContent, "PUT", "/api/goals/seen", jsonBody(t, fields{"cycle": "2026-01"})) // an old screen
	if got := c.goals(turned); !got.Closed.Seen {
		t.Error("asked again")
	}
	if got := c.goals("2027-01-26"); got.Closed.Cycle.String() != "2027-02" || got.Closed.Seen {
		t.Errorf("the next cycle: %+v", got.Closed)
	}
}

// What a goal pays was saved before, so it takes nothing from the cycle. The bank still charges it.
func TestAGoalPays(t *testing.T) {
	t.Parallel()
	c, card, _ := saver(t)
	leo := c.person("Léo")
	rent := c.fixed(card.ID, "Aluguel", 5000, 5, "2027-02")
	trip := c.goal("Viagem", 360000, 100000, nil)
	before := c.cycle("today=" + turned)
	check := func(what string, used, invoice int64) store.Goal {
		t.Helper()
		g, now := c.goals(turned), c.cycle("today="+turned)
		if g.Goals[0].UsedCents != used || g.Goals[0].SavedCents != 100000-used || g.FreeCents != 95000 {
			t.Errorf("%s: used %d, has %d, free %d", what, g.Goals[0].UsedCents, g.Goals[0].SavedCents, g.FreeCents)
		}
		if now.Left != before.Left || now.Totals != before.Totals || now.Cards[0].InvoiceCents != before.Cards[0].InvoiceCents+invoice {
			t.Errorf("%s: %+v, left %d, invoice %d", what, now.Totals, now.Left, now.Cards[0].InvoiceCents)
		}
		return g.Goals[0]
	}
	paid := func(cents int, more fields) fields {
		body := with(purchase(card.ID, "2026-12-26", int64(cents), "Pousada"), "goal_id", trip)
		for k, v := range more {
			body[k] = v
		}
		return c.post("/api/transactions", body)
	}
	hotel := paid(-30000, fields{"fixed_id": rent}) // it does not pay both
	check("a purchase", 30000, 30000)
	paid(5000, fields{"kind": "refund"})
	check("a refund", 25000, 25000)
	paid(-8000, fields{"shares": []fields{share(leo, 6000)}})
	check("a shared one", 27000, 33000)

	c.post("/api/plans", fields{"id": uuid.New(), "account_id": card.ID, "date": "2026-12-27", "total_cents": -30000, "description": "Mala", "count": 3, "goal_id": trip})
	got := check("instalments", 57000, 43000) // all of it leaves the goal, and one is in the invoice
	if len(got.Uses) != 4 || got.Uses[0].Description != "Mala" || got.Uses[0].AmountCents != 30000 {
		t.Errorf("uses: %+v", got.Uses)
	}
	// Another goal, or none, is of the whole purchase.
	all := call[[]store.Transaction](c, http.StatusOK, "GET", "/api/transactions?cycle=2027-03", nil)
	i := slices.IndexFunc(all, func(x store.Transaction) bool { return x.Installment != nil })
	if i < 0 || all[i].GoalID == nil || *all[i].GoalID != trip {
		t.Fatalf("the next instalment: %+v", all)
	}
	c.put(http.StatusOK, "/api/transactions/"+all[i].ID.String(), purchase2(all[i]))
	if g, now := c.goals(turned).Goals[0], c.cycle("today="+turned); g.UsedCents != 27000 || now.Totals.Installments != 10000 {
		t.Errorf("without the goal: used %d, %+v", g.UsedCents, now.Totals)
	}
	c.put(http.StatusOK, "/api/transactions/"+all[i].ID.String(), with(purchase2(all[i]), "goal_id", trip))
	check("with it again", 57000, 43000)

	// Only spending uses it.
	c.post("/api/transactions", with(purchase(card.ID, "2026-12-26", 700, "Renda"), "goal_id", trip))
	c.want(http.StatusUnprocessableEntity, "POST", "/api/transactions", jsonBody(t, with(purchase(card.ID, "2026-12-26", -1, "x"), "goal_id", uuid.New())))
	if used := c.goals(turned).Goals[0].UsedCents; used != 57000 {
		t.Errorf("used %d", used)
	}

	// Deleting the goal gives back what it has, and does not charge the cycle for what it paid.
	left := c.cycle("today=" + turned).Left
	c.want(noContent, "DELETE", "/api/goals/"+trip.String())
	if got := c.goals(turned); len(got.Goals) != 0 || got.FreeCents != 95000+43000 {
		t.Errorf("deleted: %+v", got)
	}
	if now := c.cycle("today=" + turned); now.Left != left {
		t.Errorf("left %d, and it was %d", now.Left, left)
	}
	c.want(http.StatusNotFound, "DELETE", "/api/goals/"+trip.String())
	c.move(http.StatusUnprocessableEntity, turned, to(trip, 1))
	c.put(http.StatusOK, "/api/transactions/"+hotel["id"].(uuid.UUID).String(), with(without(hotel, "id"), "description", "Hotel")) // it can still be corrected
}

func purchase2(x store.Transaction) fields {
	return fields{"account_id": x.AccountID, "date": x.Date, "amount_cents": x.AmountCents, "description": x.Description, "goal_id": nil}
}

// The statement confirms what was written by hand, and it stays paid by the goal.
func TestImportKeepsTheGoal(t *testing.T) {
	t.Parallel()
	c, _, _ := twoUsers(t)
	card := c.account("credit_card", "Cartão")
	trip := c.goal("Viagem", 360000, 900000, nil)
	file := statementFile(t, "card.ofx")
	first := c.review(file, "").confirm()
	single, count := fields(nil), 0
	for _, item := range first["items"].([]fields) {
		if item["installment"] != nil && single == nil {
			single = item
		}
	}
	if single == nil {
		t.Fatal("the file has no instalment")
	}
	// Written down as a single purchase, but the bank says that it has instalments.
	c.post("/api/transactions", with(purchase(card.ID, single["date"].(string), int64(single["amount_cents"].(float64)), single["description"].(string)), "goal_id", trip))
	c.importFile(file)
	uses := c.goals("2026-12-20").Goals[0].Uses
	for _, x := range c.transactions("2026-11-01", "2027-10-31") {
		if x.GoalID != nil {
			if count++; *x.GoalID != trip || x.Installment == nil {
				t.Errorf("%+v", x)
			}
		}
	}
	if count < 2 || len(uses) != 1 {
		t.Errorf("%d instalments paid by the goal, as %d uses", count, len(uses))
	}
}

func TestInvalidGoals(t *testing.T) {
	t.Parallel()
	c, _, _ := twoUsers(t)
	good := fields{"id": uuid.New(), "name": "Viagem", "icon": "plane", "target_cents": 1, "due": nil, "start_cents": 0}
	for key, value := range map[string]any{"name": " ", "icon": "rocket", "target_cents": 0, "start_cents": -1, "due": "1999-12", "id": uuid.UUID{}} {
		res := c.do("POST", "/api/goals", withBody(encoded(t, with(good, key, value))))
		if got := encodedBody(t, res); res.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(got, key) {
			t.Errorf("%s: %d %s", key, res.StatusCode, got)
		}
	}
	id := c.goal("Viagem", 1, 0, nil)
	c.move(http.StatusUnprocessableEntity, turned)
	c.move(http.StatusUnprocessableEntity, turned, to(id, 0))
	c.move(http.StatusUnprocessableEntity, turned, to(id, 1), to(id, 1))
	c.want(http.StatusUnprocessableEntity, "GET", "/api/goals?today=soon")
	c.want(http.StatusUnprocessableEntity, "PUT", "/api/goals/seen", jsonBody(t, fields{"cycle": "1999-01"}))
}

func encoded(t *testing.T, body fields) string {
	t.Helper()
	text, err := json.Marshal(body)
	must(t, err)
	return string(text)
}

func encodedBody(t *testing.T, res *http.Response) string {
	t.Helper()
	var body map[string]any
	must(t, json.NewDecoder(res.Body).Decode(&body))
	return encoded(t, body)
}

func TestGoalsAreIsolated(t *testing.T) {
	t.Parallel()
	for name, onlyTheCode := range map[string]bool{"both barriers": false, "only the filter in the code": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ana, bia, db := twoUsers(t)
			if onlyTheCode {
				conn := connect(t, db.owner)
				for _, table := range []string{"users", "goals", "goal_moves", "accounts", "transactions", "plans", "budgets", "closings"} {
					exec(t, conn, "ALTER TABLE "+table+" DISABLE ROW LEVEL SECURITY")
				}
			}
			card := ana.card(1, 500000)
			ana.put(noContent, "/api/cycles/2027-01/plan", fields{"income_cents": 480000, "save_cents": 80000})
			trip := ana.goal("Viagem", 360000, 100, nil)
			ana.move(noContent, turned, to(trip, 500))
			ana.post("/api/transactions", with(purchase(card.ID, "2026-12-26", -50, "Pousada"), "goal_id", trip))
			before, _ := json.Marshal(ana.goals("2027-01-26"))

			if got := bia.goals("2027-01-26"); len(got.Goals) != 0 || got.FreeCents != 0 || got.Closed != nil {
				t.Errorf("Bia sees %+v", got)
			}
			own := bia.account("checking", "Conta")
			bia.want(http.StatusNotFound, "PUT", "/api/goals/"+trip.String(), jsonBody(t, fields{"name": "Bia", "icon": "car", "target_cents": 1, "due": nil, "start_cents": 0}))
			bia.want(http.StatusNotFound, "DELETE", "/api/goals/"+trip.String())
			bia.move(http.StatusUnprocessableEntity, turned, to(trip, -100))
			bia.want(noContent, "PUT", "/api/goals/seen", jsonBody(t, fields{"cycle": "2027-02"}))
			bia.want(http.StatusUnprocessableEntity, "POST", "/api/transactions", jsonBody(t, with(purchase(own.ID, "2026-12-01", -1, "x"), "goal_id", trip)))
			bia.want(http.StatusUnprocessableEntity, "POST", "/api/plans", jsonBody(t, fields{
				"id": uuid.New(), "account_id": own.ID, "date": "2026-12-01", "total_cents": -300, "description": "x", "count": 3, "goal_id": trip}))
			if after, _ := json.Marshal(ana.goals("2027-01-26")); string(after) != string(before) {
				t.Errorf("Bia changed the goals of Ana\nbefore %s\nafter  %s", before, after)
			}
			if !onlyTheCode {
				for _, table := range []string{"goals", "goal_moves"} {
					seesOnlyOwnRows(t, connect(t, db.app), ana.user().ID, table, "user_id")
				}
			}
		})
	}
}
