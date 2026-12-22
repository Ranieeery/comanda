package integration

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Ranieeery/comanda/internal/server"
	"github.com/Ranieeery/comanda/internal/store"
)

func TestMigrateTwiceChangesNothing(t *testing.T) {
	t.Parallel()
	db := emptyDatabase(t)
	first, err := store.Migrate(t.Context(), db.owner)
	must(t, err)
	if len(first) == 0 {
		t.Fatal("no migration was applied")
	}
	second, err := store.Migrate(t.Context(), db.owner)
	must(t, err)
	if len(second) != 0 {
		t.Errorf("applied again: %v", second)
	}
}

func TestRefusesToStart(t *testing.T) {
	t.Parallel()
	migrated, empty := migratedDatabase(t), emptyDatabase(t)
	for name, c := range map[string]struct{ url, want string }{
		"as superuser":                      {migrated.admin, "Row-Level Security"},
		"as owner of the tables":            {migrated.owner, "Row-Level Security"},
		"as member of a role that bypasses": {migrated.member, "Row-Level Security"},
		"without migrations":                {empty.app, "comanda migrate"},
	} {
		s, err := store.Open(t.Context(), c.url)
		if err == nil {
			s.Close()
			t.Errorf("started %s", name)
		} else if !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %q does not mention %q", name, err, c.want)
		}
	}
}

func TestReadyDependsOnTheDatabase(t *testing.T) {
	t.Parallel()
	s := open(t, migratedDatabase(t).app)
	h := server.New(s, server.Options{})
	status := func(path string) int {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		return w.Code
	}
	if got := status("/ready"); got != http.StatusOK {
		t.Errorf("ready with database: %d", got)
	}
	s.Close()
	if got := status("/ready"); got != http.StatusServiceUnavailable {
		t.Errorf("ready without database: %d", got)
	}
	if got := status("/health"); got != http.StatusOK {
		t.Errorf("health without database: %d", got)
	}
}
