package server

import (
	"net/http"
	"slices"
	"uuid"

	"github.com/Ranieeery/comanda/internal/date"
	"github.com/Ranieeery/comanda/internal/store"
)

func (s *server) goalRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/goals", s.signedIn(s.listGoals))
	mux.HandleFunc("POST /api/goals", s.signedIn(s.createGoal))
	mux.HandleFunc("PUT /api/goals/{id}", s.signedIn(s.updateGoal))
	mux.HandleFunc("DELETE /api/goals/{id}", s.signedIn(s.remove(s.db.DeleteGoal)))
	mux.HandleFunc("POST /api/goals/moves", s.signedIn(s.moveGoals))
	mux.HandleFunc("PUT /api/goals/seen", s.signedIn(s.leaveWithoutGoal))
}

func (s *server) listGoals(w http.ResponseWriter, r *http.Request, session store.Session) {
	today, ok := queryDay(w, r, "today")
	if !ok {
		return
	}
	goals, err := s.db.Goals(r.Context(), session.UserID, today)
	s.answer(w, r, http.StatusOK, goals, err)
}

func (s *server) createGoal(w http.ResponseWriter, r *http.Request, session store.Session) {
	var in struct {
		ID uuid.UUID `json:"id"`
		store.GoalInput
	}
	if !read(w, r, &in) {
		return
	}
	bad := checkGoal(&in.GoalInput)
	if bad.required("id", in.ID); bad.answered(w) {
		return
	}
	s.done(w, r, s.db.CreateGoal(r.Context(), session.UserID, in.ID, in.GoalInput))
}

func (s *server) updateGoal(w http.ResponseWriter, r *http.Request, session store.Session) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in store.GoalInput
	if !read(w, r, &in) || checkGoal(&in).answered(w) {
		return
	}
	s.done(w, r, s.db.UpdateGoal(r.Context(), session.UserID, id, in))
}

func checkGoal(in *store.GoalInput) invalid {
	bad := invalid{}
	bad.text("name", &in.Name, maxName)
	if !slices.Contains(icons, in.Icon) {
		bad["icon"] = "is not one of the known icons"
	}
	if in.TargetCents < 1 || in.TargetCents > maxAmountCents {
		bad["target_cents"] = "must be from 1 to 100000000000"
	}
	if in.StartCents < 0 || in.StartCents > maxAmountCents {
		bad["start_cents"] = "must be from 0 to 100000000000"
	}
	if in.Due != nil {
		bad.day("due", in.Due.First())
	}
	return bad
}

func (s *server) moveGoals(w http.ResponseWriter, r *http.Request, session store.Session) {
	var in struct {
		ID    uuid.UUID        `json:"id"`
		Today date.Date        `json:"today"`
		Moves []store.GoalMove `json:"moves"`
	}
	if !read(w, r, &in) {
		return
	}
	bad := invalid{}
	bad.required("id", in.ID)
	bad.day("today", in.Today)
	if len(in.Moves) == 0 || len(in.Moves) > 100 {
		bad["moves"] = "must have from 1 to 100"
	}
	seen := map[uuid.UUID]bool{}
	for _, m := range in.Moves {
		if m.AmountCents == 0 || max(m.AmountCents, -m.AmountCents) > maxAmountCents || seen[m.GoalID] {
			bad["moves"] = "must have an amount, and one for each goal"
		}
		seen[m.GoalID] = true
	}
	if bad.answered(w) {
		return
	}
	s.done(w, r, s.db.MoveGoals(r.Context(), session.UserID, in.ID, in.Today, in.Moves))
}

func (s *server) leaveWithoutGoal(w http.ResponseWriter, r *http.Request, session store.Session) {
	var in struct {
		Cycle date.Month `json:"cycle"`
	}
	if !read(w, r, &in) {
		return
	}
	bad := invalid{}
	if bad.day("cycle", in.Cycle.First()); bad.answered(w) {
		return
	}
	s.done(w, r, s.db.LeaveWithoutGoal(r.Context(), session.UserID, in.Cycle))
}
