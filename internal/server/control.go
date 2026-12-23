package server

import (
	"net/http"
	"strings"
	"time"

	"github.com/Ranieeery/comanda/internal/store"
)

func (s *server) controlRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/sessions", s.signedIn(s.listDevices))
	mux.HandleFunc("DELETE /api/sessions/{id}", s.signedIn(s.remove(s.db.EndDevice)))
	mux.HandleFunc("GET /api/export", s.signedIn(recently(s.export)))
	mux.HandleFunc("DELETE /api/me", s.signedIn(recently(s.deleteUser)))
	mux.HandleFunc("DELETE /api/records", s.signedIn(recently(s.clearRecords)))
}

const recentLogin = 10 * time.Minute

// recently asks for another login, so that a session copied or left open is not enough. Google
// may not ask for the password, so the lock of the device is still what protects it.
func recently(next sessionHandler) sessionHandler {
	return func(w http.ResponseWriter, r *http.Request, session store.Session) {
		if time.Since(session.CreatedAt) > recentLogin {
			problem(w, http.StatusForbidden, "sign in again to do this")
			return
		}
		next(w, r, session)
	}
}

func (s *server) listDevices(w http.ResponseWriter, r *http.Request, session store.Session) {
	devices, err := s.db.Devices(r.Context(), session)
	s.answer(w, r, http.StatusOK, devices, err)
}

func (s *server) deleteUser(w http.ResponseWriter, r *http.Request, session store.Session) {
	if err := s.db.DeleteUser(r.Context(), session.UserID); err != nil {
		s.fail(w, r, err)
		return
	}
	s.setCookie(w, sessionCookie, "", -1)
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) clearRecords(w http.ResponseWriter, r *http.Request, session store.Session) {
	if err := s.db.ClearRecords(r.Context(), session.UserID); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// export sends everything as JSON, or the transactions as a spreadsheet.
func (s *server) export(w http.ResponseWriter, r *http.Request, session store.Session) {
	kind, name, read := "application/json", "comanda.json", s.db.Export
	switch r.URL.Query().Get("format") {
	case "json":
	case "csv":
		kind, name, read = "text/csv; charset=utf-8", "comanda.csv", s.db.ExportCSV
	default:
		invalid{"format": "must be json or csv"}.answered(w)
		return
	}
	data, err := read(r.Context(), session.UserID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Write(data)
}

// device names a browser and its system, only to tell the sessions apart. The order matters:
// most browsers also claim to be others.
func device(agent string) string {
	find := func(names [][2]string) string {
		for _, n := range names {
			if strings.Contains(agent, n[0]) {
				return n[1]
			}
		}
		return ""
	}
	browser := find([][2]string{{"Edg", "Edge"}, {"OPR/", "Opera"}, {"SamsungBrowser", "Samsung Internet"}, {"Firefox", "Firefox"},
		{"FxiOS", "Firefox"}, {"CriOS", "Chrome"}, {"Chrome", "Chrome"}, {"Safari", "Safari"}})
	system := find([][2]string{{"Android", "Android"}, {"iPhone", "iPhone"}, {"iPad", "iPad"}, {"Windows", "Windows"},
		{"Macintosh", "Mac"}, {"CrOS", "ChromeOS"}, {"Linux", "Linux"}})
	return strings.Trim(browser+", "+system, ", ")
}
