package server

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/Ranieeery/comanda/internal/passkey"
	"github.com/Ranieeery/comanda/internal/store"
)

func (s *server) lockRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/lock/challenge", s.evenLocked(s.lockChallenge))
	mux.HandleFunc("POST /api/lock/open", s.evenLocked(s.openLock))
	mux.HandleFunc("PUT /api/lock", s.signedIn(s.setLock))
	mux.HandleFunc("DELETE /api/lock", s.signedIn(s.endLock))
}

func (s *server) lockChallenge(w http.ResponseWriter, r *http.Request, session store.Session) {
	challenge, err := s.db.LockChallenge(r.Context(), session)
	s.answer(w, r, http.StatusOK, map[string][]byte{"challenge": challenge}, err)
}

func (s *server) setLock(w http.ResponseWriter, r *http.Request, session store.Session) {
	var in struct {
		passkey.Answer
		Credential []byte `json:"credential"`
		PublicKey  []byte `json:"public_key"`
	}
	if !read(w, r, &in) {
		return
	}
	bad := invalid{}
	if len(in.Credential) < 1 || len(in.Credential) > 1023 {
		bad["credential"] = "must have from 1 to 1023 bytes"
	}
	if len(in.PublicKey) > 2000 {
		bad["public_key"] = "is too long"
	}
	if bad.answered(w) {
		return
	}
	challenge, _, err := s.db.TakeChallenge(r.Context(), session)
	if err == nil {
		err = refused(s.site.CheckNew(challenge, in.Answer, in.PublicKey))
	}
	if err == nil {
		err = s.db.SetLock(r.Context(), session, in.Credential, in.PublicKey)
	}
	s.lockDone(w, r, err)
}

func (s *server) openLock(w http.ResponseWriter, r *http.Request, session store.Session) {
	var in struct {
		passkey.Answer
		Signature []byte `json:"signature"`
	}
	if !read(w, r, &in) {
		return
	}
	challenge, key, err := s.db.TakeChallenge(r.Context(), session)
	if err == nil {
		err = refused(s.site.Check(challenge, in.Answer, in.Signature, key))
	}
	if err == nil {
		err = s.db.OpenLock(r.Context(), session)
	}
	s.lockDone(w, r, err)
}

func (s *server) endLock(w http.ResponseWriter, r *http.Request, session store.Session) {
	s.done(w, r, s.db.DeleteLock(r.Context(), session))
}

type refusal struct{ error }

func refused(err error) error {
	if err == nil {
		return nil
	}
	return refusal{err}
}

func (s *server) lockDone(w http.ResponseWriter, r *http.Request, err error) {
	if no, ok := errors.AsType[refusal](err); ok || errors.Is(err, store.ErrNoChallenge) {
		if ok {
			slog.WarnContext(r.Context(), "the lock did not open", "error", no.error)
		}
		problem(w, http.StatusForbidden, "the device did not prove who it is")
		return
	}
	s.done(w, r, err)
}
