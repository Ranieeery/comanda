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

func TestLocalLoginStaysOnThisMachine(t *testing.T) {
	for _, c := range []struct {
		publicURL, addr, portIsPrivate string
		ok                             bool
	}{
		{"", "", "", true},
		{"http://localhost:8090", "", "", true},
		{"http://127.0.0.1:8090", "[::1]:8090", "", true},
		{"https://comanda.example.com", "", "", false},
		{"http://192.168.0.10:8090", "", "", false},
		{"http://localhost.example.com", "", "", false},
		{"", ":8090", "", false},
		{"", "0.0.0.0:8090", "", false},
		{"", "192.168.0.10:8090", "", false},
		{"", ":8090", "true", true},
	} {
		t.Setenv("DATABASE_URL", "postgres://localhost/comanda")
		t.Setenv("LOCAL_LOGIN", "true")
		t.Setenv("PUBLIC_URL", c.publicURL)
		t.Setenv("ADDR", c.addr)
		t.Setenv("LOCAL_LOGIN_PORT_IS_PRIVATE", c.portIsPrivate)
		if _, err := Load(); (err == nil) != c.ok {
			t.Errorf("%+v: %v", c, err)
		}
	}
}

func TestCloudRunNeedsAnExplicitPublicURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost/comanda")
	t.Setenv("K_SERVICE", "comanda")
	t.Setenv("ADDR", ":8080")
	t.Setenv("PUBLIC_URL", "")
	if _, err := Load(); err == nil {
		t.Error("started without PUBLIC_URL")
	}
	t.Setenv("PUBLIC_URL", "https://comanda.example.com")
	if _, err := Load(); err != nil {
		t.Error(err)
	}
	t.Setenv("PUBLIC_URL", "http://localhost:8090")
	t.Setenv("LOCAL_LOGIN", "true")
	t.Setenv("LOCAL_LOGIN_PORT_IS_PRIVATE", "true")
	if _, err := Load(); err == nil {
		t.Error("started with local login")
	}
}

func TestPublicURLNeedsHTTPS(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost/comanda")
	t.Setenv("PUBLIC_URL", "http://comanda.example.com")
	if _, err := Load(); err == nil {
		t.Error("accepted sessions over plain HTTP")
	}
}
