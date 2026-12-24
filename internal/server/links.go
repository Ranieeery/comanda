package server

import (
	"net/http"
	"uuid"

	"github.com/Ranieeery/comanda/internal/date"
	"github.com/Ranieeery/comanda/internal/push"
	"github.com/Ranieeery/comanda/internal/store"
)

const maxCode = 20 // with the spaces and hyphens that a person may type

func (s *server) linkRoutes(mux *http.ServeMux) {
	// For the owner of the tab.
	mux.HandleFunc("POST /api/people/{id}/invitation", s.signedIn(s.invite))
	mux.HandleFunc("DELETE /api/people/{id}/link", s.signedIn(s.remove(s.db.Unlink)))
	mux.HandleFunc("PUT /api/people/{id}/shown", s.signedIn(s.showAmounts))
	mux.HandleFunc("PUT /api/people/{id}/claim", s.signedIn(s.answerClaim))

	// For who owes. The code goes in the body, so that it stays out of addresses.
	mux.HandleFunc("POST /api/invitations/preview", s.signedIn(s.invitation))
	mux.HandleFunc("POST /api/invitations/accept", s.signedIn(s.acceptInvitation))
	mux.HandleFunc("GET /api/owed", s.signedIn(s.listOwed))
	mux.HandleFunc("GET /api/owed/{id}", s.signedIn(s.owedTab))
	mux.HandleFunc("PUT /api/owed/{id}", s.signedIn(s.setCounting))
	mux.HandleFunc("PUT /api/owed/{id}/hiding", s.signedIn(s.setHiding))
	mux.HandleFunc("DELETE /api/owed/{id}", s.signedIn(s.remove(s.db.LeaveOwed)))
	mux.HandleFunc("PUT /api/owed/{id}/seen", s.signedIn(s.remove(s.db.SeeOwed)))
	mux.HandleFunc("PUT /api/owed/{id}/claim", s.signedIn(s.claimPayment))
	mux.HandleFunc("DELETE /api/owed/{id}/claim", s.signedIn(s.remove(s.db.DropClaim)))
}

func (s *server) invite(w http.ResponseWriter, r *http.Request, session store.Session) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	link, err := s.db.Invite(r.Context(), session.UserID, id)
	s.answer(w, r, http.StatusCreated, link, err)
}

func (s *server) showAmounts(w http.ResponseWriter, r *http.Request, session store.Session) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct{ Today date.Date }
	if !read(w, r, &in) {
		return
	}
	bad := invalid{}
	if bad.day("today", in.Today); bad.answered(w) {
		return
	}
	to, err := s.db.ShowAmounts(r.Context(), session.UserID, id, in.Today)
	if to != nil && err == nil {
		s.tell(r.Context(), to.UserID, push.Message{Title: to.Name + " avisou o valor", Body: "Toque para ver a comanda.", Tag: "tab-" + to.ID.String(), URL: "/#devo/" + to.ID.String()})
	}
	s.done(w, r, err)
}

func (s *server) answerClaim(w http.ResponseWriter, r *http.Request, session store.Session) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in store.ClaimAnswer
	if !read(w, r, &in) {
		return
	}
	bad := invalid{}
	bad.required("id", in.ID)
	if in.Received && in.TransactionID == nil {
		if in.AccountID == nil {
			bad["account_id"] = "is required, or transaction_id"
		}
		bad.text("description", &in.Description, maxDescription)
	}
	if bad.answered(w) {
		return
	}
	to, err := s.db.AnswerClaim(r.Context(), session.UserID, id, in)
	if to != nil && err == nil {
		s.tell(r.Context(), to.UserID, push.Message{Title: to.Name + " não encontrou o pagamento", Body: "Confira o Pix antes de avisar de novo.", Tag: "claim-" + to.ID.String(), URL: "/#devo/" + to.ID.String()})
	}
	s.done(w, r, err)
}

func (s *server) invitation(w http.ResponseWriter, r *http.Request, session store.Session) {
	var in struct{ Code string }
	if !read(w, r, &in) {
		return
	}
	bad := invalid{}
	if bad.text("code", &in.Code, maxCode); bad.answered(w) {
		return
	}
	name, err := s.db.Invitation(r.Context(), session.UserID, in.Code)
	s.answer(w, r, http.StatusOK, map[string]string{"name": name}, err)
}

func (s *server) acceptInvitation(w http.ResponseWriter, r *http.Request, session store.Session) {
	var in struct {
		Code   string
		Counts bool
		Hides  *bool
		Today  date.Date
	}
	if !read(w, r, &in) {
		return
	}
	bad := invalid{}
	bad.text("code", &in.Code, maxCode)
	if bad.day("today", in.Today); bad.answered(w) {
		return
	}
	id, err := s.db.AcceptInvitation(r.Context(), session.UserID, in.Code, in.Counts, in.Hides, in.Today)
	s.answer(w, r, http.StatusCreated, map[string]uuid.UUID{"id": id}, err)
}

func (s *server) listOwed(w http.ResponseWriter, r *http.Request, session store.Session) {
	today, ok := queryDay(w, r, "today")
	if !ok {
		return
	}
	tabs, err := s.db.OwedTabs(r.Context(), session.UserID, today)
	s.answer(w, r, http.StatusOK, tabs, err)
}

func (s *server) owedTab(w http.ResponseWriter, r *http.Request, session store.Session) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	today, ok := queryDay(w, r, "today")
	if !ok {
		return
	}
	tab, err := s.db.OwedTab(r.Context(), session.UserID, id, today)
	s.answer(w, r, http.StatusOK, tab, err)
}

func (s *server) setCounting(w http.ResponseWriter, r *http.Request, session store.Session) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Counts bool
		Today  date.Date
	}
	if !read(w, r, &in) {
		return
	}
	bad := invalid{}
	if bad.day("today", in.Today); bad.answered(w) {
		return
	}
	s.done(w, r, s.db.SetCounting(r.Context(), session.UserID, id, in.Counts, in.Today))
}

func (s *server) setHiding(w http.ResponseWriter, r *http.Request, session store.Session) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct{ Hides *bool }
	if !read(w, r, &in) {
		return
	}
	bad := invalid{}
	if in.Hides == nil { // a missing one would show the amounts
		bad["hides"] = "is required"
	}
	if bad.answered(w) {
		return
	}
	s.done(w, r, s.db.SetHiding(r.Context(), session.UserID, id, *in.Hides))
}

func (s *server) claimPayment(w http.ResponseWriter, r *http.Request, session store.Session) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in store.ClaimInput
	if !read(w, r, &in) {
		return
	}
	bad := invalid{}
	bad.required("id", in.ID)
	bad.day("date", in.Date)
	if in.AmountCents < 1 || in.AmountCents > maxAmountCents {
		bad["amount_cents"] = "must be from 1 to 100000000000"
	}
	if bad.answered(w) {
		return
	}
	to, err := s.db.ClaimPayment(r.Context(), session.UserID, id, in)
	if to != nil && err == nil {
		s.tell(r.Context(), to.UserID, push.Message{Title: to.Name + " avisou que pagou", Body: "Confira e confirme.", Tag: "claim-" + to.ID.String(), URL: "/#comanda/" + to.ID.String()})
	}
	s.done(w, r, err)
}
