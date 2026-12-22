package config

import (
	"strings"
	"testing"
)

func TestLoadReportsEveryProblem(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("ADDR", "8090")
	_, err := Load()
	if err == nil {
		t.Fatal("invalid settings were accepted")
	}
	for _, want := range []string{"DATABASE_URL", "ADDR"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%q does not mention %s", err, want)
		}
	}
}

func TestListensOnlyOnThisMachineByDefault(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost/comanda")
	t.Setenv("ADDR", "")
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(c.Addr, "127.0.0.1:") {
		t.Errorf("listens on %s", c.Addr)
	}
}
