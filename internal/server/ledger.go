package server

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"
	"uuid"

	"golang.org/x/text/unicode/norm"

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
	mux.HandleFunc("PUT /api/categories/{id}", s.signedIn(s.renameCategory))
	mux.HandleFunc("DELETE /api/categories/{id}", s.signedIn(s.remove(s.db.DeleteCategory)))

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
	if in.Kind != store.Checking && in.Kind != store.CreditCard {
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
	if name, ok := readName(w, r); ok {
		category, err := s.db.CreateCategory(r.Context(), session.UserID, name)
		s.answer(w, r, http.StatusCreated, category, err)
	}
}

func (s *server) renameCategory(w http.ResponseWriter, r *http.Request, session store.Session) {
	if id, name, ok := rename(w, r); ok {
		category, err := s.db.RenameCategory(r.Context(), session.UserID, id, name)
		s.answer(w, r, http.StatusOK, category, err)
	}
}

func (s *server) listTransactions(w http.ResponseWriter, r *http.Request, session store.Session) {
	bad := invalid{}
	day := func(name string) store.Date {
		date, err := store.ParseDate(r.URL.Query().Get(name))
		if err != nil {
			bad[name] = "must be a date such as 2026-12-31"
		}
		return date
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
	var in store.Transaction
	if !read(w, r, &in) {
		return
	}
	bad := checkTransaction(&in.TransactionInput)
	if in.ID == (uuid.UUID{}) {
		bad["id"] = "is required"
	}
	if bad.answered(w) {
		return
	}
	stored, created, err := s.db.CreateTransaction(r.Context(), session.UserID, in)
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
	if in.AccountID == (uuid.UUID{}) {
		bad["account_id"] = "is required"
	}
	if y := in.Date.Year(); y < 2000 || y > 2099 {
		bad["date"] = "must be from 2000 to 2099"
	}
	if in.AmountCents == 0 || in.AmountCents > maxAmountCents || in.AmountCents < -maxAmountCents {
		bad["amount_cents"] = "must not be zero nor exceed 100000000000"
	}
	bad.text("description", &in.Description, maxDescription)
	return bad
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
	case errors.Is(err, store.ErrNameTaken), errors.Is(err, store.ErrAccountInUse):
		problem(w, http.StatusConflict, err.Error())
	case errors.Is(err, store.ErrUnknownAccount):
		invalid{"account_id": "does not exist"}.answered(w)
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
