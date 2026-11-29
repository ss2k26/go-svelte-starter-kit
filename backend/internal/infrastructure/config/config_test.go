package config

import (
	"strings"
	"testing"
)

func set(t *testing.T, kv map[string]string) {
	t.Helper()
	for _, k := range []string{"APP_ENV", "PUBLIC_URL", "DB_PASSWORD", "COOKIE_SECURE", "COOKIE_SAMESITE", "DB_DRIVER", "CORS_ALLOWED_ORIGINS", "CAPTCHA_PROVIDER", "TRUSTED_PROXIES",
		"DB_DSN", "DB_HOST", "DB_PORT", "DB_NAME", "DB_USER", "DB_SSLMODE"} {
		t.Setenv(k, "")
	}
	for k, v := range kv {
		t.Setenv(k, v)
	}
}

func TestDevelopmentDefaults(t *testing.T) {
	set(t, nil)
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.Production() || c.CaptchaProvider != "pow" || c.CaptchaMode != "adaptive" || len(c.CaptchaHMACKey) != 32 {
		t.Fatalf("unexpected defaults %+v", c)
	}
}

func TestProductionGate(t *testing.T) {
	set(t, map[string]string{"APP_ENV": "production", "PUBLIC_URL": "http://insecure.example.com", "DB_DRIVER": "memory", "COOKIE_SECURE": "false"})
	_, err := Load()
	if err == nil {
		t.Fatal("unsafe production config accepted")
	}
	for _, want := range []string{"PUBLIC_URL must be https", "COOKIE_SECURE must be true", "DB_DRIVER=memory"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("missing complaint %q in %v", want, err)
		}
	}
	set(t, map[string]string{"APP_ENV": "production", "PUBLIC_URL": "https://fondasi.example.com", "DB_PASSWORD": "x", "CORS_ALLOWED_ORIGINS": "*"})
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "explicit origins") {
		t.Fatalf("wildcard CORS must be refused: %v", err)
	}
	set(t, map[string]string{"APP_ENV": "production", "PUBLIC_URL": "https://fondasi.example.com", "DB_PASSWORD": "x"})
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Warnings) == 0 {
		t.Fatal("expected hardening warnings (pepper, verified e-mail, mail driver)")
	}
}

func TestSameSiteNoneNeedsSecure(t *testing.T) {
	set(t, map[string]string{"COOKIE_SAMESITE": "None", "COOKIE_SECURE": "false"})
	if _, err := Load(); err == nil {
		t.Fatal("SameSite=None without Secure accepted")
	}
}

func TestDatabaseDrivers(t *testing.T) {
	for in, want := range map[string][3]string{ // DB_DRIVER -> store, host, port
		"":           {"sqlite", "", ""},
		"mysql":      {"mysql", "mysql84", "3306"},
		"mariadb":    {"mariadb", "mariadb", "3306"},
		"postgresql": {"postgres", "postgres", "5432"},
		"memory":     {"memory", "", ""},
	} {
		set(t, map[string]string{"DB_DRIVER": in})
		c, err := Load()
		if err != nil {
			t.Fatalf("%q: %v", in, err)
		}
		if got := [3]string{c.Store, c.DBHost, c.DBPort}; got != want {
			t.Errorf("%q: %v, want %v", in, got, want)
		}
	}
	set(t, map[string]string{"DB_DRIVER": "oracle"})
	if _, err := Load(); err == nil {
		t.Fatal("unknown driver accepted")
	}
	set(t, map[string]string{"DB_DRIVER": "mariadb", "DB_DSN": "u:p@tcp(db:3306)/x?parseTime=true"})
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "clientFoundRows") {
		t.Fatalf("incomplete MySQL DSN accepted: %v", err)
	}
	set(t, map[string]string{"DB_DRIVER": "postgres", "APP_ENV": "production", "PUBLIC_URL": "https://x.example.com"})
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "DB_PASSWORD") {
		t.Fatalf("production without a database password: %v", err)
	}
}
