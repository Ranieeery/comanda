package server

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
	"uuid"

	"golang.org/x/text/unicode/norm"

	"github.com/Ranieeery/comanda/internal/date"
	"github.com/Ranieeery/comanda/internal/statement"
	"github.com/Ranieeery/comanda/internal/store"
)

const (
	maxName        = 60
	maxDescription = 200
	maxAmountCents = 100_000_000_000 // R$ 1 billion, far above any real use
	maxPeriodDays  = 366
)

func (s *server) ledgerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/accounts", s.signedIn(s.listAccounts))
	mux.HandleFunc("POST /api/accounts", s.signedIn(s.createAccount))
	mux.HandleFunc("PUT /api/accounts/{id}", s.signedIn(s.renameAccount))
	mux.HandleFunc("DELETE /api/accounts/{id}", s.signedIn(s.remove(s.db.DeleteAccount)))

	mux.HandleFunc("GET /api/categories", s.signedIn(s.listCategories))
	mux.HandleFunc("POST /api/categories", s.signedIn(s.createCategory))
	mux.HandleFunc("PUT /api/categories/{id}", s.signedIn(s.updateCategory))
	mux.HandleFunc("DELETE /api/categories/{id}", s.signedIn(s.remove(s.db.DeleteCategory)))

	mux.HandleFunc("GET /api/suggestion", s.signedIn(s.suggestion))
	mux.HandleFunc("GET /api/transactions", s.signedIn(s.listTransactions))
	mux.HandleFunc("POST /api/transactions", s.signedIn(s.createTransaction))
	mux.HandleFunc("PUT /api/transactions/{id}", s.signedIn(s.updateTransaction))
	mux.HandleFunc("DELETE /api/transactions/{id}", s.signedIn(s.remove(s.db.DeleteTransaction)))
}

func (s *server) listAccounts(w http.ResponseWriter, r *http.Request, session store.Session) {
	accounts, err := s.db.Accounts(r.Context(), session.UserID)
	s.answer(w, r, http.StatusOK, accounts, err)
}

func (s *server) createAccount(w http.ResponseWriter, r *http.Request, session store.Session) {
	var in struct{ Kind, Name string }
	if !read(w, r, &in) {
		return
	}
	bad := invalid{}
	if in.Kind != statement.Checking && in.Kind != statement.CreditCard {
		bad["kind"] = "must be checking or credit_card"
	}
	bad.text("name", &in.Name, maxName)
	if bad.answered(w) {
		return
	}
	account, err := s.db.CreateAccount(r.Context(), session.UserID, in.Kind, in.Name)
	s.answer(w, r, http.StatusCreated, account, err)
}

func (s *server) renameAccount(w http.ResponseWriter, r *http.Request, session store.Session) {
	if id, name, ok := rename(w, r); ok {
		account, err := s.db.RenameAccount(r.Context(), session.UserID, id, name)
		s.answer(w, r, http.StatusOK, account, err)
	}
}

func (s *server) listCategories(w http.ResponseWriter, r *http.Request, session store.Session) {
	categories, err := s.db.Categories(r.Context(), session.UserID)
	s.answer(w, r, http.StatusOK, categories, err)
}

func (s *server) createCategory(w http.ResponseWriter, r *http.Request, session store.Session) {
	if name, icon, ok := readCategory(w, r); ok {
		category, err := s.db.CreateCategory(r.Context(), session.UserID, name, cmp.Or(icon, "tag"))
		s.answer(w, r, http.StatusCreated, category, err)
	}
}

func (s *server) updateCategory(w http.ResponseWriter, r *http.Request, session store.Session) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if name, icon, ok := readCategory(w, r); ok {
		category, err := s.db.UpdateCategory(r.Context(), session.UserID, id, name, icon)
		s.answer(w, r, http.StatusOK, category, err)
	}
}

// icons are the ones that the app knows how to draw. A test compares them with the contract.
var icons = []string{
	"tag", "home", "cart", "food", "bag", "car", "heart", "ticket", "repeat", "school", "money",
	"pet", "gift", "plane", "bolt", "phone", "game", "cup", "tool", "dumbbell",
}

// readCategory gives an empty icon when none was sent.
func readCategory(w http.ResponseWriter, r *http.Request) (name, icon string, ok bool) {
	var in struct{ Name, Icon string }
	if !read(w, r, &in) {
		return "", "", false
	}
	bad := invalid{}
	bad.text("name", &in.Name, maxName)
	if in.Icon != "" && !slices.Contains(icons, in.Icon) {
		bad["icon"] = "is not one of the known icons"
	}
	return in.Name, in.Icon, !bad.answered(w)
}

// listTransactions takes a cycle, or a period.
func (s *server) listTransactions(w http.ResponseWriter, r *http.Request, session store.Session) {
	if r.URL.Query().Has("cycle") {
		cycle, ok := queryMonth(w, r, "cycle")
		if !ok {
			return
		}
		transactions, err := s.db.TransactionsOfCycle(r.Context(), session.UserID, cycle)
		s.answer(w, r, http.StatusOK, transactions, err)
		return
	}
	bad := invalid{}
	day := func(name string) date.Date {
		day, err := date.Parse(r.URL.Query().Get(name))
		if err != nil {
			bad[name] = "must be a date such as 2026-12-31"
		}
		return day
	}
	from, to := day("from"), day("to")
	if days := from.DaysUntil(to); len(bad) == 0 && (days < 0 || days > maxPeriodDays) {
		bad["to"] = "must be from 0 to 366 days after from"
	}
	if bad.answered(w) {
		return
	}
	transactions, err := s.db.Transactions(r.Context(), session.UserID, from, to)
	s.answer(w, r, http.StatusOK, transactions, err)
}

func (s *server) createTransaction(w http.ResponseWriter, r *http.Request, session store.Session) {
	var in struct {
		ID uuid.UUID `json:"id"`
		store.TransactionInput
	}
	if !read(w, r, &in) {
		return
	}
	bad := checkTransaction(&in.TransactionInput)
	bad.required("id", in.ID)
	if bad.answered(w) {
		return
	}
	stored, created, err := s.db.CreateTransaction(r.Context(), session.UserID, in.ID, in.TransactionInput, r.URL.Query().Get("restore") == "true")
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	s.answer(w, r, status, stored, err)
}

func (s *server) updateTransaction(w http.ResponseWriter, r *http.Request, session store.Session) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in store.TransactionInput
	if !read(w, r, &in) || checkTransaction(&in).answered(w) {
		return
	}
	stored, err := s.db.UpdateTransaction(r.Context(), session.UserID, id, in)
	s.answer(w, r, http.StatusOK, stored, err)
}

func checkTransaction(in *store.TransactionInput) invalid {
	bad := invalid{}
	bad.required("account_id", in.AccountID)
	bad.entry(in.Date, in.AmountCents, &in.Description)
	if in.AmountCents != 0 {
		bad.kind(&in.Kind, in.AmountCents)
		bad.people(in.Kind, in.AmountCents, in.PersonID, in.Shares)
	}
	return bad
}

// kind checks that the kind agrees with the sign. Without it, the sign decides.
func (bad invalid) kind(kind *string, cents int64) {
	switch *kind {
	case "":
		if *kind = statement.Income; cents < 0 {
			*kind = statement.Expense
		}
	case statement.Transfer:
	case statement.Expense, statement.Income, statement.Refund, statement.Repayment:
		if (*kind == statement.Expense) != (cents < 0) {
			bad["kind"] = "does not agree with the sign of amount_cents"
		}
	default:
		bad["kind"] = "must be expense, income, refund, transfer or repayment"
	}
}

// suggestion is what to offer while a description is typed.
func (s *server) suggestion(w http.ResponseWriter, r *http.Request, session store.Session) {
	day, ok := queryDay(w, r, "date")
	if !ok {
		return
	}
	found, err := s.db.Suggest(r.Context(), session.UserID, r.URL.Query().Get("description"), day)
	s.answer(w, r, http.StatusOK, found, err)
}

func (s *server) remove(from func(ctx context.Context, userID, id uuid.UUID) error) sessionHandler {
	return func(w http.ResponseWriter, r *http.Request, session store.Session) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		if err := from(r.Context(), session.UserID, id); err != nil {
			s.answer(w, r, 0, nil, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// answer writes the body, or the problem that explains the error.
func (s *server) answer(w http.ResponseWriter, r *http.Request, status int, body any, err error) {
	switch {
	case err == nil:
		write(w, status, "application/json", body)
	case errors.Is(err, store.ErrNotFound):
		problem(w, http.StatusNotFound, "not found")
	case errors.Is(err, store.ErrDeleted):
		problem(w, http.StatusGone, err.Error())
	case errors.Is(err, store.ErrNameTaken), errors.Is(err, store.ErrAccountInUse),
		errors.Is(err, store.ErrStaleReview), errors.Is(err, store.ErrNotLatest), errors.Is(err, store.ErrBadClosing),
		errors.Is(err, store.ErrPersonInUse), errors.Is(err, store.ErrTabOpen), errors.Is(err, store.ErrNotEnough),
		errors.Is(err, store.ErrLinked), errors.Is(err, store.ErrOwnInvitation), errors.Is(err, store.ErrStaleClaim):
		problem(w, http.StatusConflict, err.Error())
	case errors.Is(err, store.ErrUnknownAccount):
		invalid{"account_id": "does not exist"}.answered(w)
	case errors.Is(err, store.ErrUnknownFixed):
		invalid{"fixed_id": "does not exist"}.answered(w)
	case errors.Is(err, store.ErrUnknownGoal):
		invalid{"goal_id": "does not exist"}.answered(w)
	case errors.Is(err, store.ErrUnknownPerson):
		invalid{"person_id": "does not exist"}.answered(w)
	case errors.Is(err, store.ErrNoDueDay):
		invalid{"due_day": "is needed to know which invoice this one is. Import the open one first"}.answered(w)
	case errors.Is(err, store.ErrNotACard):
		invalid{"due_day": "only for a credit card"}.answered(w)
	case errors.Is(err, store.ErrUnknownCategory):
		invalid{"category_id": "does not exist"}.answered(w)
	default:
		s.fail(w, r, err)
	}
}

func rename(w http.ResponseWriter, r *http.Request) (id uuid.UUID, name string, ok bool) {
	if id, ok = pathID(w, r); !ok {
		return id, "", false
	}
	name, ok = readName(w, r)
	return id, name, ok
}

func readName(w http.ResponseWriter, r *http.Request) (string, bool) {
	var in struct{ Name string }
	if !read(w, r, &in) {
		return "", false
	}
	bad := invalid{}
	bad.text("name", &in.Name, maxName)
	return in.Name, !bad.answered(w)
}

// An ID that is not a UUID belongs to nothing.
func pathID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		problem(w, http.StatusNotFound, "not found")
	}
	return id, err == nil
}

// invalid says what is wrong with each field of a request.
type invalid map[string]string

// text removes the spaces around the value and checks it. Some systems send "ú" as two
// characters, and NFC joins them so that equal names are equal in the database.
func (bad invalid) text(field string, value *string, limit int) {
	*value = norm.NFC.String(strings.TrimSpace(*value))
	switch {
	case *value == "":
		bad[field] = "is required"
	case utf8.RuneCountInString(*value) > limit:
		bad[field] = "is too long"
	case strings.ContainsFunc(*value, unicode.IsControl): // PostgreSQL refuses a NUL
		bad[field] = "has invalid characters"
	}
}

// answered reports whether there was something wrong, after answering the request.
func (bad invalid) answered(w http.ResponseWriter) bool {
	if len(bad) == 0 {
		return false
	}
	write(w, http.StatusUnprocessableEntity, "application/problem+json", map[string]any{
		"title": http.StatusText(http.StatusUnprocessableEntity), "status": http.StatusUnprocessableEntity,
		"detail": "some fields are invalid", "fields": bad,
	})
	return true
}
