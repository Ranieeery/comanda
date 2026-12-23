package server

import (
	"errors"
	"net/http"

	"github.com/Ranieeery/comanda/internal/push"
	"github.com/Ranieeery/comanda/internal/store"
)

func (s *server) pushRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/push", s.signedIn(s.pushState))
	mux.HandleFunc("PUT /api/push", s.signedIn(s.setPush))
	mux.HandleFunc("DELETE /api/push", s.signedIn(s.endPush))
	mux.HandleFunc("POST /api/push/test", s.signedIn(s.testPush))
}

// pushState has what the browser needs to turn the notifications on, and tells if they are.
func (s *server) pushState(w http.ResponseWriter, r *http.Request, session store.Session) {
	var state struct {
		Key      []byte  `json:"key"`
		Endpoint *string `json:"endpoint"`
	}
	key, err := s.db.PushKey(r.Context(), session.UserID)
	if err == nil {
		state.Key, err = push.PublicKey(key)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	device, err := s.db.PushDevice(r.Context(), session)
	if err == nil {
		state.Endpoint = &device.Endpoint
	} else if errors.Is(err, store.ErrNotFound) {
		err = nil
	}
	s.answer(w, r, http.StatusOK, state, err)
}

func (s *server) setPush(w http.ResponseWriter, r *http.Request, session store.Session) {
	var in struct {
		Endpoint  string `json:"endpoint"`
		PublicKey []byte `json:"public_key"`
		Secret    []byte `json:"secret"`
	}
	if !read(w, r, &in) {
		return
	}
	device := push.Device{Endpoint: in.Endpoint, PublicKey: in.PublicKey, Secret: in.Secret}
	if invalid(device.Check()).answered(w) {
		return
	}
	s.done(w, r, s.db.SavePushDevice(r.Context(), session, device))
}

func (s *server) endPush(w http.ResponseWriter, r *http.Request, session store.Session) {
	s.done(w, r, s.db.DeletePushDevice(r.Context(), session.UserID, session.ID))
}

// testPush shows a notification now, so that the person knows that the next ones will arrive.
func (s *server) testPush(w http.ResponseWriter, r *http.Request, session store.Session) {
	device, err := s.db.PushDevice(r.Context(), session)
	if err != nil {
		s.answer(w, r, 0, nil, err)
		return
	}
	key, err := s.db.PushKey(r.Context(), session.UserID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	err = s.push.Send(r.Context(), key, device, push.Message{
		Title: "Avisos ligados", Body: "Eles vão chegar assim neste aparelho.", Tag: "test", URL: "/#ajustes",
	})
	if errors.Is(err, push.ErrGone) {
		if err := s.db.DeletePushDevice(r.Context(), session.UserID, session.ID); err != nil {
			s.fail(w, r, err)
			return
		}
		err = store.ErrNotFound
	}
	s.done(w, r, err)
}
