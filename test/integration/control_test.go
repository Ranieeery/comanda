package integration

import (
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Ranieeery/comanda/internal/store"
)

func TestDevices(t *testing.T) {
	t.Parallel()
	phone, s, db := newClient(t)
	agent := func(text string) func(*http.Request) {
		return func(r *http.Request) { r.Header.Set("User-Agent", text) }
	}
	phone.want(noContent, "POST", "/api/auth/local", agent("Mozilla/5.0 (Linux; Android 16) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/150.0 Mobile Safari/537.36"))
	computer := &client{t: t, h: phone.h}
	computer.want(noContent, "POST", "/api/auth/local", agent("Mozilla/5.0 (Windows NT 10.0) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/150.0 Safari/537.36 Edg/150.0"))

	devices := call[[]store.Device](computer, http.StatusOK, "GET", "/api/sessions", nil)
	if len(devices) != 2 || !devices[0].Current || devices[0].Name != "Edge, Windows" || devices[1].Current || devices[1].Name != "Chrome, Android" {
		t.Fatalf("devices: %+v", devices)
	}
	bia := signIn(t, s, "bia")
	computer.want(http.StatusNotFound, "DELETE", "/api/sessions/"+bia.ID.String())
	computer.want(noContent, "DELETE", "/api/sessions/"+devices[1].ID.String())
	phone.want(http.StatusUnauthorized, "GET", "/api/me")
	computer.want(http.StatusOK, "GET", "/api/me")

	// Another login in the same browser takes the place of the session that it had.
	computer.want(noContent, "POST", "/api/auth/local")
	if n := count(t, db, `SELECT count(*) FROM sessions WHERE user_id <> $1`, bia.UserID); n != 1 {
		t.Errorf("%d sessions after signing in again", n)
	}
}

func TestExportAndDeletion(t *testing.T) {
	t.Parallel()
	ana, bia, db := twoUsers(t)
	admin := connect(t, db.admin)
	card, bank := ana.card(1, 500000), ana.account("checking", "=Conta")
	leo := ana.person("Léo")
	rent := ana.fixed(bank.ID, "Aluguel", 150000, 5, "2027-01")
	ana.put(noContent, "/api/cycles/2027-01/plan", fields{"income_cents": 480000, "save_cents": 0})
	ana.post("/api/transactions", with(purchase(card.ID, "2026-12-10", -123456, `Jantar; "caro"`), "shares", []fields{share(leo, 5)}))
	ana.post("/api/transactions", with(purchase(bank.ID, "2026-12-11", -150000, "Aluguel"), "fixed_id", rent))
	ana.importFile(statementFile(t, "card.ofx"))
	other := bia.account("checking", "Conta da Bia")
	bia.post("/api/transactions", purchase(other.ID, "2026-12-10", -1, "Compra da Bia"))

	file := func(format string) string {
		res := ana.do("GET", "/api/export?format="+format)
		body, err := io.ReadAll(res.Body)
		must(t, err)
		if res.StatusCode != http.StatusOK || !strings.Contains(res.Header.Get("Content-Disposition"), "comanda."+format) {
			t.Fatalf("export as %s: %d %v", format, res.StatusCode, res.Header)
		}
		if strings.Contains(string(body), "Bia") {
			t.Errorf("the %s of Ana has data of Bia", format)
		}
		return string(body)
	}
	var all map[string]any
	must(t, json.Unmarshal([]byte(file("json")), &all))
	for table, rows := range map[string]int{"accounts": 2, "people": 1, "shares": 1, "fixed_expenses": 1, "budgets": 1, "imports": 1} {
		if got, _ := all[table].([]any); len(got) != rows {
			t.Errorf("%d %s in the file", len(got), table)
		}
	}
	csv := file("csv")
	for _, line := range []string{
		"\ufeffData;Descrição;Valor;",
		`10/12/2026;"Jantar; ""caro""";-1234,56;0,05;Léo;Gasto;Cartão;;;;`,
		"11/12/2026;Aluguel;-1500,00;0,00;;Gasto;'=Conta;;Aluguel;;",
		";11 de 12;Sim",
	} {
		if !strings.Contains(csv, line) {
			t.Errorf("missing %q in\n%s", line, csv)
		}
	}
	ana.want(http.StatusUnprocessableEntity, "GET", "/api/export?format=xls")

	// Both need a recent login.
	exec(t, admin, `UPDATE sessions SET created_at = now() - interval '11 minutes'`)
	ana.want(http.StatusForbidden, "GET", "/api/export?format=json")
	ana.want(http.StatusForbidden, "DELETE", "/api/me")
	ana.want(http.StatusOK, "GET", "/api/me")
	exec(t, admin, `UPDATE sessions SET created_at = now()`)
	id := ana.user().ID
	ana.want(noContent, "DELETE", "/api/me")
	ana.want(http.StatusUnauthorized, "GET", "/api/me")

	// Nothing of Ana stays, in any table, and Bia has everything.
	for _, table := range userTables(t, admin) {
		column := "user_id"
		if table == "users" {
			column = "id"
		}
		if n := count(t, db, "SELECT count(*) FROM "+pgx.Identifier{table}.Sanitize()+" WHERE "+column+" = $1", id); n != 0 {
			t.Errorf("%d rows of Ana in %s", n, table)
		}
	}
	if got := bia.transactions("2026-12-01", "2026-12-31"); len(got) != 1 {
		t.Errorf("Bia has %d transactions", len(got))
	}
}

func TestClearingKeepsWhatWasSetUp(t *testing.T) {
	t.Parallel()
	ana, bia, db := twoUsers(t)
	admin := connect(t, db.admin)
	card, bank := ana.card(1, 500000), ana.account("checking", "Conta")
	leo := ana.person("Léo")
	rent := ana.fixed(bank.ID, "Aluguel", 150000, 5, "2020-01")
	ended := ana.fixed(bank.ID, "Academia", 9000, 5, "2020-01")
	later := ana.fixed(bank.ID, "Escola", 70000, 5, "2090-01")
	exec(t, admin, `INSERT INTO fixed_amounts (user_id, fixed_id, from_cycle, amount_cents) SELECT user_id, id, '2020-05-01', 0 FROM fixed_expenses WHERE id = $1`, ended)
	exec(t, admin, `INSERT INTO fixed_amounts (user_id, fixed_id, from_cycle, amount_cents) SELECT user_id, id, '2020-06-01', 160000 FROM fixed_expenses WHERE id = $1`, rent)
	for cycle, income := range map[string]int{"2020-01": 300000, "2020-03": 480000, "2090-01": 900000} {
		ana.put(noContent, "/api/cycles/"+cycle+"/plan", fields{"income_cents": income, "save_cents": 100})
	}
	bought := ana.post("/api/transactions", with(purchase(card.ID, "2026-12-10", -1000, "Jantar"), "shares", []fields{share(leo, 500)}))
	ana.post("/api/transactions", with(purchase(bank.ID, "2026-12-11", -150000, "Aluguel"), "fixed_id", rent))
	plan := ana.post("/api/plans", fields{"id": uuid.New(), "account_id": card.ID, "date": "2026-12-01", "total_cents": -300, "description": "Fone", "count": 3})
	trip, gone := ana.goal("Viagem", 360000, 7000, nil), ana.goal("Notebook", 1000, 500, nil)
	ana.move(noContent, "2026-12-20", to(trip, 100), to(gone, 100))
	ana.post("/api/transactions", with(purchase(card.ID, "2026-12-12", -50, "Pousada"), "goal_id", gone))
	ana.want(noContent, "DELETE", "/api/goals/"+gone.String())
	ana.importFile(statementFile(t, "card.ofx"))
	other := bia.account("checking", "Conta da Bia")
	bia.post("/api/transactions", purchase(other.ID, "2026-12-10", -1, "Compra da Bia"))

	id := ana.user().ID
	rows := func(table string) int {
		return count(t, db, "SELECT count(*) FROM "+pgx.Identifier{table}.Sanitize()+" WHERE user_id = $1", id)
	}
	before := map[string]int{}
	for _, table := range []string{"accounts", "categories", "people", "closings", "sessions"} {
		before[table] = rows(table)
	}
	exec(t, admin, `UPDATE sessions SET created_at = now() - interval '11 minutes'`)
	ana.want(http.StatusForbidden, "DELETE", "/api/records")
	if rows("transactions") == 0 {
		t.Fatal("cleared without a recent login")
	}
	exec(t, admin, `UPDATE sessions SET created_at = now()`)
	ana.want(noContent, "DELETE", "/api/records")

	for _, table := range []string{"transactions", "plans", "shares", "imports", "import_entries", "goal_moves"} {
		if n := rows(table); n != 0 {
			t.Errorf("%d rows in %s", n, table)
		}
	}
	for table, n := range before {
		if got := rows(table); got != n || n == 0 {
			t.Errorf("%s had %d rows and has %d", table, n, got)
		}
	}
	// What was planned goes on from the current cycle, without a history of cycles with nothing.
	var today string
	must(t, admin.QueryRow(t.Context(), `SELECT (now() AT TIME ZONE timezone)::date::text FROM users WHERE id = $1`, id).Scan(&today))
	if past := call[[]store.PastCycle](ana, http.StatusOK, "GET", "/api/cycles/past?today="+today, nil); len(past) != 0 {
		t.Errorf("%d past cycles", len(past))
	}
	now := ana.cycle("today=" + today)
	if now.Plan == nil || now.Plan.IncomeCents != 480000 || now.Totals.Fixed != 160000 || now.Totals.Occasional != 0 {
		t.Errorf("the current cycle: %+v %+v", now.Plan, now.Totals)
	}
	if got := ana.goals(today); got.FreeCents != 0 || got.Closed != nil || len(got.Goals) != 1 || got.Goals[0].SavedCents != 7000 {
		t.Errorf("the goals: %+v", got)
	}
	if n := count(t, db, `SELECT count(*) FROM budgets WHERE user_id = $1`, id); n != 2 {
		t.Errorf("%d plans, and the one of 2090 should also be there", n)
	}
	if n := count(t, db, `SELECT count(*) FROM fixed_expenses WHERE id = $1`, ended); n != 0 {
		t.Error("a fixed expense that ended has no past to explain any more")
	}
	if n := count(t, db, `SELECT count(*) FROM fixed_amounts WHERE fixed_id = $1 AND from_cycle = '2090-01-01'`, later); n != 1 {
		t.Error("a fixed expense that did not start yet changed")
	}

	// What a slow phone sends again does not come back, and the same file can be imported again.
	ana.want(http.StatusGone, "POST", "/api/transactions", jsonBody(t, bought))
	ana.want(http.StatusGone, "POST", "/api/plans", jsonBody(t, plan))
	ana.importFile(statementFile(t, "card.ofx"))
	if rows("transactions") == 0 {
		t.Error("the file was not imported again")
	}
	if got := bia.transactions("2026-12-01", "2026-12-31"); len(got) != 1 {
		t.Errorf("Bia has %d transactions", len(got))
	}
	ana.want(noContent, "DELETE", "/api/records")
	ana.want(noContent, "DELETE", "/api/records") // with nothing to delete
}

func userTables(t *testing.T, conn *pgx.Conn) []string {
	t.Helper()
	rows, err := conn.Query(t.Context(), `SELECT relname::text FROM pg_class WHERE relnamespace = 'public'::regnamespace AND relkind = 'r' AND relname <> 'schema_migrations'`)
	must(t, err)
	tables, err := pgx.CollectRows(rows, pgx.RowTo[string])
	must(t, err)
	return tables
}

// Every future table goes in the export, unless it is here with a reason.
func TestEveryTableIsExported(t *testing.T) {
	t.Parallel()
	c, _, db := twoUsers(t)
	out := []string{
		"users",                  // as "user"
		"identities", "sessions", // the login
		"import_entries", "deleted", // only the fingerprints of files, and IDs
		"locks", "push_keys", "push_devices", // only work in the browser that gave them
		"links", "link_counting", // only join two accounts. The tab is exported by its owner.
	}
	var all map[string]any
	must(t, json.NewDecoder(c.do("GET", "/api/export?format=json").Body).Decode(&all))
	for _, table := range userTables(t, connect(t, db.admin)) {
		if _, in := all[table]; in == slices.Contains(out, table) {
			t.Errorf("%s: exported %v", table, in)
		}
	}
}

func TestWhatWasDeletedStaysDeleted(t *testing.T) {
	t.Parallel()
	ana, bia, _ := twoUsers(t)
	card, other := ana.card(1, nil), bia.account("checking", "Conta")
	bought := ana.post("/api/transactions", purchase(card.ID, "2026-12-10", -1000, "Loja"))
	plan := ana.post("/api/plans", fields{"id": uuid.New(), "account_id": card.ID, "date": "2026-12-01", "total_cents": -300, "description": "Fone", "count": 3})
	ana.want(noContent, "DELETE", "/api/transactions/"+bought["id"].(uuid.UUID).String())
	ana.want(noContent, "DELETE", "/api/plans/"+plan["id"].(uuid.UUID).String())

	early := purchase(card.ID, "2026-12-10", -1000, "Ainda a caminho")
	ana.want(http.StatusNotFound, "DELETE", "/api/transactions/"+early["id"].(uuid.UUID).String())

	// The phone only now finds a connection.
	ana.want(http.StatusGone, "POST", "/api/transactions", jsonBody(t, early))
	ana.want(http.StatusGone, "POST", "/api/transactions", jsonBody(t, bought))
	ana.want(http.StatusGone, "POST", "/api/plans", jsonBody(t, plan))
	bia.post("/api/transactions", with(bought, "account_id", other.ID)) // IDs only matter to their user
	ana.post("/api/transactions?restore=true", bought)
	if got := ana.transactions("2026-12-01", "2026-12-31"); len(got) != 1 {
		t.Errorf("%d transactions", len(got))
	}
}
