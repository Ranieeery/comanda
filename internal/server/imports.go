package server

import (
	"fmt"
	"io"
	"net/http"
	"regexp"
	"uuid"

	"github.com/Ranieeery/comanda/internal/budget"
	"github.com/Ranieeery/comanda/internal/date"
	"github.com/Ranieeery/comanda/internal/statement"
	"github.com/Ranieeery/comanda/internal/store"
)

const maxImportItems = 2000

func (s *server) importRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/imports/review", s.signedIn(s.reviewImport))
	mux.HandleFunc("POST /api/forecast", s.signedIn(s.applyForecast))
	mux.HandleFunc("GET /api/imports", s.signedIn(s.listImports))
	mux.HandleFunc("POST /api/imports", s.signedIn(s.createImport))
	mux.HandleFunc("DELETE /api/imports/{id}", s.signedIn(s.remove(s.db.UndoImport)))

	mux.HandleFunc("GET /api/plans", s.signedIn(s.listPlans))
	mux.HandleFunc("POST /api/plans", s.signedIn(s.createPlan))
	mux.HandleFunc("DELETE /api/plans/{id}", s.signedIn(s.remove(s.db.DeletePlan)))
	mux.HandleFunc("DELETE /api/plans/{id}/expected", s.signedIn(s.endPlan))
}

type review struct {
	AccountKind string       `json:"account_kind"`
	AccountID   *uuid.UUID   `json:"account_id"` // null when the user has to choose or create it
	From        date.Date    `json:"from"`
	To          date.Date    `json:"to"`
	Known       int          `json:"known"` // entries of the file left out, because they were imported before
	Items       []reviewItem `json:"items"`
	Opening     *int64       `json:"opening_cents"`
	// Of an invoice that did not open yet. Its entries are not items to import.
	Forecast *store.Forecast `json:"forecast"`
}

type reviewItem struct {
	Key         string                 `json:"key"`
	Date        date.Date              `json:"date"`
	AmountCents int64                  `json:"amount_cents"`
	Kind        string                 `json:"kind"`
	Description string                 `json:"description"`
	CategoryID  *uuid.UUID             `json:"category_id"`
	Installment *statement.Installment `json:"installment"`
	FixedID     *uuid.UUID             `json:"fixed_id"`  // the fixed expense that it seems to pay
	PersonID    *uuid.UUID             `json:"person_id"` // who the user last chose for the store
	Match       *reviewMatch           `json:"match"`
}

type reviewMatch struct {
	TransactionID uuid.UUID `json:"transaction_id"`
	Date          date.Date `json:"date"`
	AmountCents   int64     `json:"amount_cents"`
	Description   string    `json:"description"`
	// To use when they are the same. What the user chose stays, unless the bank says it is a transfer.
	Kind       string         `json:"kind"`
	CategoryID *uuid.UUID     `json:"category_id"`
	FixedID    *uuid.UUID     `json:"fixed_id"`
	PersonID   *uuid.UUID     `json:"person_id"`
	Shares     []budget.Share `json:"shares"`
	Expected   bool           `json:"expected"`
	Sure       bool           `json:"sure"`
}

// readStatement answers by itself when the body is not a statement.
func readStatement(w http.ResponseWriter, r *http.Request) (file statement.Statement, ok bool) {
	if r.Header.Get("Content-Type") != "application/x-ofx" {
		problem(w, http.StatusUnsupportedMediaType, "send application/x-ofx")
		return file, false
	}
	data, err := io.ReadAll(r.Body)
	if tooLarge(w, err) {
		return file, false
	}
	if err != nil {
		problem(w, http.StatusBadRequest, "the file did not arrive whole")
		return file, false
	}
	if file, err = statement.Parse(data); err != nil {
		invalid{"file": "is not an OFX statement of one account, in reais"}.answered(w)
		return file, false
	}
	return file, true
}

// reviewImport reads a statement and says what importing it would do. It records nothing.
func (s *server) reviewImport(w http.ResponseWriter, r *http.Request, session store.Session) {
	file, ok := readStatement(w, r)
	if !ok {
		return
	}
	accounts, err := s.db.Accounts(r.Context(), session.UserID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := review{AccountKind: file.AccountKind, From: file.From, To: file.To, Items: []reviewItem{}}
	chosen := r.URL.Query().Get("account_id")
	var options []uuid.UUID
	for _, account := range accounts {
		if account.Kind == file.AccountKind && (chosen == "" || chosen == account.ID.String()) {
			options = append(options, account.ID)
		}
	}
	if chosen != "" && len(options) == 0 {
		invalid{"account_id": "does not exist or is of another kind"}.answered(w)
		return
	}
	if len(options) != 1 {
		write(w, http.StatusOK, "application/json", out)
		return
	}
	out.AccountID = &options[0]
	if out.Forecast, err = s.db.Forecast(r.Context(), session.UserID, options[0], file, nil, false); err != nil || out.Forecast != nil {
		s.answer(w, r, http.StatusOK, out, err)
		return
	}

	background, err := s.db.Background(r.Context(), session.UserID, options[0], file)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out.Opening = background.Opening
	var fresh []statement.Item
	for _, item := range file.Items {
		if !background.Known[item.Key] {
			fresh = append(fresh, item)
		}
	}
	out.Known = len(file.Items) - len(fresh)
	matches := statement.Reconcile(fresh, background.Recorded)
	for _, item := range fresh {
		row := reviewItem{
			Key: item.Key, Date: item.Date, AmountCents: item.AmountCents, Kind: item.Kind,
			Description: item.Description, Installment: item.Installment,
		}
		if category, ok := background.Categories[item.Store]; ok {
			row.CategoryID = &category
		}
		if fixed, ok := background.Fixed[item.Key]; ok {
			row.FixedID = &fixed
		}
		if person, ok := background.People[item.Key]; ok {
			row.PersonID = &person
		}
		if match, ok := matches[item.Key]; ok {
			recorded := match.Recorded
			row.Match = &reviewMatch{
				TransactionID: recorded.ID, Date: recorded.Date, AmountCents: recorded.AmountCents,
				Description: recorded.Description, Kind: recorded.Kind, CategoryID: recorded.CategoryID, FixedID: recorded.FixedID,
				PersonID: recorded.PersonID, Shares: budget.Split(background.Shares[recorded.ID], recorded.AmountCents, item.AmountCents),
				Expected: recorded.Expected, Sure: match.Sure,
			}
			if recorded.CategoryID == nil {
				row.Match.CategoryID = row.CategoryID
			}
			if recorded.FixedID == nil && recorded.Installment == nil {
				row.Match.FixedID = row.FixedID
			}
			// On the card, a repayment is also a payment of the invoice, and the bank only sees that.
			if item.Kind == statement.Transfer && recorded.Kind != statement.Repayment {
				row.Match.Kind, row.Match.PersonID, row.Match.Shares = item.Kind, nil, []budget.Share{}
			}
		}
		out.Items = append(out.Items, row)
	}
	write(w, http.StatusOK, "application/json", out)
}

// applyForecast reads the file again, instead of trusting what the device says that it has.
func (s *server) applyForecast(w http.ResponseWriter, r *http.Request, session store.Session) {
	file, ok := readStatement(w, r)
	if !ok {
		return
	}
	bad := invalid{}
	account, err := uuid.Parse(r.URL.Query().Get("account_id"))
	if err != nil {
		bad["account_id"] = "is required"
	}
	var keep []uuid.UUID
	for _, text := range r.URL.Query()["keep"] {
		id, err := uuid.Parse(text)
		if err != nil {
			bad["keep"] = "must have only IDs"
		}
		keep = append(keep, id)
	}
	if bad.answered(w) {
		return
	}
	done, err := s.db.Forecast(r.Context(), session.UserID, account, file, keep, true)
	if err == nil && done == nil {
		invalid{"file": "is not an invoice that did not open yet"}.answered(w)
		return
	}
	s.done(w, r, err)
}

var importKey = regexp.MustCompile(`^[0-9a-f]{64}$`)

func (s *server) createImport(w http.ResponseWriter, r *http.Request, session store.Session) {
	var in store.ImportInput
	if !read(w, r, &in) {
		return
	}
	bad := invalid{}
	bad.required("id", in.ID)
	bad.required("account_id", in.AccountID)
	bad.day("from", in.From)
	bad.day("to", in.To)
	if (len(in.Items) == 0 && in.Opening == nil) || len(in.Items) > maxImportItems {
		bad["items"] = "must have from 1 to 2000 entries, or none with opening_cents"
	}
	if in.Opening != nil && max(*in.Opening, -*in.Opening) > maxAmountCents {
		bad["opening_cents"] = "is too large"
	}
	seen, linked := map[string]bool{}, map[uuid.UUID]bool{}
	for i := range in.Items {
		item := &in.Items[i]
		problems := invalid{}
		if !importKey.MatchString(item.Key) || seen[item.Key] {
			problems["key"] = "is invalid or repeated"
		}
		seen[item.Key] = true
		problems.entry(item.Date, item.AmountCents, &item.Description)
		problems.kind(&item.Kind, item.AmountCents)
		problems.people(item.Kind, item.AmountCents, item.PersonID, item.Shares)
		if n := item.Installment; n != nil && (n.Count < 2 || n.Count > 99 || n.Number < 1 || n.Number > n.Count || item.AmountCents > 0) {
			problems["installment"] = "is invalid"
		}
		if item.Installment != nil {
			item.FixedID = nil // counts as an instalment
		}
		switch item.Action {
		case store.ActionCreate, store.ActionIgnore:
			item.TransactionID = nil
		case store.ActionLink:
			if item.TransactionID == nil || linked[*item.TransactionID] {
				problems["transaction_id"] = "is required, and cannot repeat"
				break
			}
			linked[*item.TransactionID] = true
		default:
			problems["action"] = "must be create, link or ignore"
		}
		for field, what := range problems {
			bad[fmt.Sprintf("items.%d.%s", i, field)] = what
		}
	}
	if bad.answered(w) {
		return
	}
	created, err := s.db.Import(r.Context(), session.UserID, in)
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	s.answer(w, r, status, map[string]uuid.UUID{"id": in.ID}, err)
}

func (s *server) listImports(w http.ResponseWriter, r *http.Request, session store.Session) {
	imports, err := s.db.Imports(r.Context(), session.UserID)
	s.answer(w, r, http.StatusOK, imports, err)
}

func (s *server) listPlans(w http.ResponseWriter, r *http.Request, session store.Session) {
	from, ok := queryDay(w, r, "from")
	if !ok {
		return
	}
	plans, err := s.db.Plans(r.Context(), session.UserID, from)
	s.answer(w, r, http.StatusOK, plans, err)
}

func (s *server) createPlan(w http.ResponseWriter, r *http.Request, session store.Session) {
	in := store.PlanInput{Current: 1}
	if !read(w, r, &in) {
		return
	}
	bad := invalid{}
	bad.required("id", in.ID)
	bad.required("account_id", in.AccountID)
	bad.entry(in.Date, in.TotalCents, &in.Description)
	if what, wrong := bad["amount_cents"]; wrong {
		delete(bad, "amount_cents")
		bad["total_cents"] = what
	}
	bad.people(statement.Expense, in.TotalCents, nil, in.Shares)
	if in.Count < 2 || in.Count > 99 {
		bad["count"] = "must be from 2 to 99"
	} else if in.Current < 1 || in.Current > in.Count {
		bad["current"] = "must be from 1 to count"
	} else if in.TotalCents > -int64(in.Count) {
		bad["total_cents"] = "must be negative, with at least a cent for each instalment"
	} else if in.Date.AddMonths(in.Count-in.Current).Year() > 2099 {
		bad["date"] = "the last instalment must be until 2099"
	}
	if bad.answered(w) {
		return
	}
	created, err := s.db.CreatePlan(r.Context(), session.UserID, in)
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	s.answer(w, r, status, map[string]uuid.UUID{"id": in.ID}, err)
}

func (s *server) endPlan(w http.ResponseWriter, r *http.Request, session store.Session) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	after, ok := queryDay(w, r, "after")
	if !ok {
		return
	}
	if err := s.db.EndPlan(r.Context(), session.UserID, id, after); err != nil {
		s.answer(w, r, 0, nil, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func queryDay(w http.ResponseWriter, r *http.Request, name string) (date.Date, bool) {
	day, err := date.Parse(r.URL.Query().Get(name))
	ok := err == nil && day.Year() >= 2000 && day.Year() <= 2099
	if !ok {
		invalid{name: "must be a date such as 2026-12-31"}.answered(w)
	}
	return day, ok
}

func (bad invalid) required(field string, id uuid.UUID) {
	if id == (uuid.UUID{}) {
		bad[field] = "is required"
	}
}

func (bad invalid) day(field string, day date.Date) {
	if y := day.Year(); y < 2000 || y > 2099 {
		bad[field] = "must be from 2000 to 2099"
	}
}

// entry checks what every movement of money has.
func (bad invalid) entry(day date.Date, cents int64, description *string) {
	bad.day("date", day)
	if cents == 0 || cents > maxAmountCents || cents < -maxAmountCents {
		bad["amount_cents"] = "must not be zero nor exceed 100000000000"
	}
	bad.text("description", description, maxDescription)
}
