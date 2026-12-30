package internal

import (
	"net/url"
	"strings"
	"testing"
)

func setPostgresEnv(t *testing.T, user, password, database, host, port, sslMode, options string) {
	t.Helper()
	t.Setenv("POSTGRES_USER", user)
	t.Setenv("POSTGRES_PASSWORD", password)
	t.Setenv("POSTGRES_DATABASE", database)
	t.Setenv("POSTGRES_HOST", host)
	t.Setenv("POSTGRES_PORT", port)
	t.Setenv("POSTGRES_SSL_MODE", sslMode)
	t.Setenv("POSTGRES_OPTION", options)
}

func TestConnectionString(t *testing.T) {
	setPostgresEnv(t, "user", "password", "postgres", "db", "5432", "disable", "")
	got, err := connectionString()
	if err != nil {
		t.Fatalf("connectionString() error = %v", err)
	}
	want := "postgres://user:password@db:5432/postgres?sslmode=disable"
	if got != want {
		t.Fatalf("connectionString() = %q, want %q", got, want)
	}
}

func TestConnectionStringEscaping(t *testing.T) {
	password := "p@ss w0rd/?#&%+=!"
	database := "my database"
	options := "-c search_path=public,extra&timeout=5"
	setPostgresEnv(t, "user name", password, database, "db.example.com", "5432", "require", options)

	got, err := connectionString()
	if err != nil {
		t.Fatalf("connectionString() error = %v", err)
	}

	u, err := url.Parse(got)
	if err != nil {
		t.Fatalf("url.Parse(%q) error = %v", got, err)
	}
	if u.Scheme != "postgres" {
		t.Errorf("scheme = %q, want postgres", u.Scheme)
	}
	if u.Host != "db.example.com:5432" {
		t.Errorf("host = %q, want db.example.com:5432", u.Host)
	}
	if u.User.Username() != "user name" {
		t.Errorf("username = %q, want %q", u.User.Username(), "user name")
	}
	gotPassword, ok := u.User.Password()
	if !ok || gotPassword != password {
		t.Errorf("password = %q (ok=%v), want %q", gotPassword, ok, password)
	}
	if gotDB := strings.TrimPrefix(u.Path, "/"); gotDB != database {
		t.Errorf("database = %q, want %q", gotDB, database)
	}
	if got := u.Query().Get("sslmode"); got != "require" {
		t.Errorf("sslmode = %q, want require", got)
	}
	if got := u.Query().Get("options"); got != options {
		t.Errorf("options = %q, want %q", got, options)
	}
	if strings.ContainsAny(got, " ") {
		t.Errorf("connection string should not contain raw spaces: %q", got)
	}
}

func TestConnectionStringMissingEnv(t *testing.T) {
	setPostgresEnv(t, "", "", "", "", "", "", "")
	got, err := connectionString()
	if err == nil {
		t.Fatalf("connectionString() = %q, want error", got)
	}
	for _, name := range []string{
		"POSTGRES_USER",
		"POSTGRES_PASSWORD",
		"POSTGRES_DATABASE",
		"POSTGRES_HOST",
		"POSTGRES_PORT",
		"POSTGRES_SSL_MODE",
	} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error %q should mention missing %s", err, name)
		}
	}
}

func TestConnectionStringMissingSingleEnv(t *testing.T) {
	setPostgresEnv(t, "user", "password", "postgres", "", "5432", "disable", "")
	got, err := connectionString()
	if err == nil {
		t.Fatalf("connectionString() = %q, want error", got)
	}
	if !strings.Contains(err.Error(), "POSTGRES_HOST") {
		t.Errorf("error %q should mention POSTGRES_HOST", err)
	}
	if strings.Contains(err.Error(), "POSTGRES_USER") {
		t.Errorf("error %q should not mention POSTGRES_USER", err)
	}
}
