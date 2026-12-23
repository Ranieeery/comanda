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

func TestGoogleLogin(t *testing.T) {
	for _, c := range []struct {
		id, secret, emails string
		allowed            int
		ok                 bool
	}{
		{"", "", "", 0, true},
		{"id", "secret", " Ana@Example.com, bia@example.com ,", 2, true},
		{"id", "secret", "", 0, false}, // would let nobody in, or everybody by mistake
		{"id", "", "ana@example.com", 0, false},
		{"", "", "ana@example.com", 0, false},
		{"id", "secret", "example.com", 0, false},
		{"id", "secret", "ana@example.com bia@example.com", 0, false},
	} {
		t.Setenv("DATABASE_URL", "postgres://localhost/comanda")
		t.Setenv("GOOGLE_CLIENT_ID", c.id)
		t.Setenv("GOOGLE_CLIENT_SECRET", c.secret)
		t.Setenv("ALLOWED_EMAILS", c.emails)
		got, err := Load()
		if (err == nil) != c.ok || (c.ok && len(got.AllowedEmails) != c.allowed) {
			t.Errorf("%+v: %v, %v", c, got.AllowedEmails, err)
		}
		if c.allowed > 0 && got.AllowedEmails[0] != "ana@example.com" {
			t.Errorf("emails are not normalized: %v", got.AllowedEmails)
		}
	}
}

func TestPublicURLIsWrittenAsBrowsersSendIt(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost/comanda")
	for in, want := range map[string]string{
		"https://Comanda.Example.com:443/": "https://comanda.example.com",
		"https://comanda.example.com:8443": "https://comanda.example.com:8443",
		"http://localhost:80":              "http://localhost",
		"https://example.com/app":          "",
		"https://me@example.com":           "",
	} {
		t.Setenv("PUBLIC_URL", in)
		c, err := Load()
		if want == "" && err == nil {
			t.Errorf("%s was accepted", in)
		}
		if want != "" && (err != nil || c.PublicURL.String() != want) {
			t.Errorf("%s became %v, %v", in, c.PublicURL, err)
		}
	}
}
