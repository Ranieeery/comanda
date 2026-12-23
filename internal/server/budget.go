package server

import (
	"net/http"
	"uuid"

	"github.com/Ranieeery/comanda/internal/budget"
	"github.com/Ranieeery/comanda/internal/date"
	"github.com/Ranieeery/comanda/internal/store"
)

func (s *server) budgetRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/cycle", s.signedIn(s.cycle))
	mux.HandleFunc("GET /api/cycles/past", s.signedIn(s.pastCycles))
	mux.HandleFunc("PUT /api/cycles/{cycle}/closing", s.signedIn(s.setClosing))
	mux.HandleFunc("PUT /api/cycles/{cycle}/plan", s.signedIn(s.setPlan))
	mux.HandleFunc("PUT /api/accounts/{id}/card", s.signedIn(s.setCard))

	mux.HandleFunc("PUT /api/fixed/{id}", s.signedIn(s.putFixed))
	mux.HandleFunc("POST /api/fixed", s.signedIn(s.createFixed))
	mux.HandleFunc("DELETE /api/fixed/{id}", s.signedIn(s.endFixed))
}

// cycle takes today from the device, which knows where the person is.
func (s *server) cycle(w http.ResponseWriter, r *http.Request, session store.Session) {
	today, ok := queryDay(w, r, "today")
	if !ok {
		return
	}
	var id *date.Month
	if r.URL.Query().Has("id") {
		month, ok := queryMonth(w, r, "id")
		if !ok {
			return
		}
		id = &month
	}
	cycle, err := s.db.Cycle(r.Context(), session.UserID, today, id)
	s.answer(w, r, http.StatusOK, cycle, err)
}

func (s *server) pastCycles(w http.ResponseWriter, r *http.Request, session store.Session) {
	today, ok := queryDay(w, r, "today")
	if !ok {
		return
	}
	past, err := s.db.PastCycles(r.Context(), session.UserID, today)
	s.answer(w, r, http.StatusOK, past, err)
}

func (s *server) setClosing(w http.ResponseWriter, r *http.Request, session store.Session) {
	cycle, ok := pathMonth(w, r)
	if !ok {
		return
	}
	var in struct {
		Closes date.Date `json:"closes"`
	}
	if !read(w, r, &in) {
		return
	}
	bad := invalid{}
	if bad.day("closes", in.Closes); bad.answered(w) {
		return
	}
	s.done(w, r, s.db.SetClosing(r.Context(), session.UserID, cycle, in.Closes))
}

func (s *server) setPlan(w http.ResponseWriter, r *http.Request, session store.Session) {
	cycle, ok := pathMonth(w, r)
	if !ok {
		return
	}
	var in budget.Plan
	if !read(w, r, &in) {
		return
	}
	bad := invalid{}
	if in.IncomeCents < 0 || in.IncomeCents > maxAmountCents {
		bad["income_cents"] = "must be from 0 to 100000000000"
	}
	if in.SaveCents < 0 || in.SaveCents > maxAmountCents {
		bad["save_cents"] = "must be from 0 to 100000000000"
	}
	if bad.answered(w) {
		return
	}
	s.done(w, r, s.db.SetPlan(r.Context(), session.UserID, cycle, in))
}

func (s *server) setCard(w http.ResponseWriter, r *http.Request, session store.Session) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		DueDay     *int   `json:"due_day"`
		LimitCents *int64 `json:"limit_cents"`
	}
	if !read(w, r, &in) {
		return
	}
	bad := invalid{}
	if in.DueDay != nil && (*in.DueDay < 1 || *in.DueDay > 31) {
		bad["due_day"] = "must be from 1 to 31"
	}
	if in.LimitCents != nil && (*in.LimitCents < 1 || *in.LimitCents > maxAmountCents) {
		bad["limit_cents"] = "must be from 1 to 100000000000"
	}
	if bad.answered(w) {
		return
	}
	account, err := s.db.SetCard(r.Context(), session.UserID, id, in.DueDay, in.LimitCents)
	s.answer(w, r, http.StatusOK, account, err)
}

func (s *server) createFixed(w http.ResponseWriter, r *http.Request, session store.Session) {
	var in struct {
		ID uuid.UUID `json:"id"`
		store.FixedInput
	}
	if !read(w, r, &in) {
		return
	}
	bad := checkFixed(&in.FixedInput)
	if bad.required("id", in.ID); bad.answered(w) {
		return
	}
	s.done(w, r, s.db.CreateFixed(r.Context(), session.UserID, in.ID, in.FixedInput))
}

func (s *server) putFixed(w http.ResponseWriter, r *http.Request, session store.Session) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in store.FixedInput
	if !read(w, r, &in) || checkFixed(&in).answered(w) {
		return
	}
	s.done(w, r, s.db.UpdateFixed(r.Context(), session.UserID, id, in))
}

func checkFixed(in *store.FixedInput) invalid {
	bad := invalid{}
	bad.text("name", &in.Name, maxName)
	bad.required("account_id", in.AccountID)
	bad.day("from", in.From.First())
	if in.AmountCents < 1 || in.AmountCents > maxAmountCents {
		bad["amount_cents"] = "must be from 1 to 100000000000"
	}
	if in.Day < 1 || in.Day > 31 {
		bad["day"] = "must be from 1 to 31"
	}
	return bad
}

func (s *server) endFixed(w http.ResponseWriter, r *http.Request, session store.Session) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	from, ok := queryMonth(w, r, "from")
	if !ok {
		return
	}
	s.done(w, r, s.db.EndFixed(r.Context(), session.UserID, id, from))
}

func (s *server) done(w http.ResponseWriter, r *http.Request, err error) {
	if err != nil {
		s.answer(w, r, 0, nil, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// A cycle outside these years has no meaning, and could overflow the dates of the database.
func validMonth(text string) (date.Month, bool) {
	month, err := date.ParseMonth(text)
	return month, err == nil && month.First().Year() >= 2000 && month.First().Year() <= 2099
}

func queryMonth(w http.ResponseWriter, r *http.Request, name string) (date.Month, bool) {
	month, ok := validMonth(r.URL.Query().Get(name))
	if !ok {
		invalid{name: "must be a month such as 2026-12"}.answered(w)
	}
	return month, ok
}

func pathMonth(w http.ResponseWriter, r *http.Request) (date.Month, bool) {
	month, ok := validMonth(r.PathValue("cycle"))
	if !ok {
		problem(w, http.StatusNotFound, "not found")
	}
	return month, ok
}
