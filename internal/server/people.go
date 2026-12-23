package server

import (
	"net/http"
	"uuid"

	"github.com/Ranieeery/comanda/internal/budget"
	"github.com/Ranieeery/comanda/internal/statement"
	"github.com/Ranieeery/comanda/internal/store"
)

const maxPersonName = 30

func (s *server) peopleRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/people", s.signedIn(s.listPeople))
	mux.HandleFunc("POST /api/people", s.signedIn(s.createPerson))
	mux.HandleFunc("GET /api/people/{id}", s.signedIn(s.tab))
	mux.HandleFunc("PUT /api/people/{id}", s.signedIn(s.updatePerson))
	mux.HandleFunc("DELETE /api/people/{id}", s.signedIn(s.remove(s.db.DeletePerson)))
}

func (s *server) listPeople(w http.ResponseWriter, r *http.Request, session store.Session) {
	today, ok := queryDay(w, r, "today")
	if !ok {
		return
	}
	people, err := s.db.People(r.Context(), session.UserID, today)
	s.answer(w, r, http.StatusOK, people, err)
}

func (s *server) tab(w http.ResponseWriter, r *http.Request, session store.Session) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	today, ok := queryDay(w, r, "today")
	if !ok {
		return
	}
	tab, err := s.db.Tab(r.Context(), session.UserID, id, today)
	s.answer(w, r, http.StatusOK, tab, err)
}

func (s *server) createPerson(w http.ResponseWriter, r *http.Request, session store.Session) {
	today, ok := queryDay(w, r, "today")
	if !ok {
		return
	}
	var in struct{ Name string }
	if !read(w, r, &in) {
		return
	}
	bad := invalid{}
	if bad.text("name", &in.Name, maxPersonName); bad.answered(w) {
		return
	}
	person, err := s.db.CreatePerson(r.Context(), session.UserID, in.Name, today)
	s.answer(w, r, http.StatusCreated, person, err)
}

func (s *server) updatePerson(w http.ResponseWriter, r *http.Request, session store.Session) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	today, ok := queryDay(w, r, "today")
	if !ok {
		return
	}
	var in struct {
		Name   string
		Closed bool
	}
	if !read(w, r, &in) {
		return
	}
	bad := invalid{}
	if bad.text("name", &in.Name, maxPersonName); bad.answered(w) {
		return
	}
	person, err := s.db.UpdatePerson(r.Context(), session.UserID, id, in.Name, in.Closed, today)
	s.answer(w, r, http.StatusOK, person, err)
}

// people checks who takes part in a transaction.
func (bad invalid) people(kind string, cents int64, person *uuid.UUID, shares []budget.Share) {
	if kind == statement.Repayment && person == nil {
		bad["person_id"] = "is required in a repayment"
	}
	if len(shares) == 0 {
		return
	}
	if kind != statement.Expense && kind != statement.Refund {
		bad["shares"] = "only for an expense or a refund"
		return
	}
	if len(shares) > 100 {
		bad["shares"] = "has too many people"
		return
	}
	left := max(cents, -cents)
	seen := map[uuid.UUID]bool{}
	for _, share := range shares {
		if share.AmountCents < 1 || share.AmountCents > left || seen[share.PersonID] {
			bad["shares"] = "must be positive, up to the amount, and one for each person"
			return
		}
		left -= share.AmountCents
		seen[share.PersonID] = true
	}
}
