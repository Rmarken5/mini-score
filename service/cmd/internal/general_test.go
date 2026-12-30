package internal

import (
	"net/url"
	"strings"
	"testing"
	"time"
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

func setDBPoolEnv(t *testing.T, maxOpen, maxIdle, lifetime string) {
	t.Helper()
	t.Setenv("DB_MAX_OPEN_CONNS", maxOpen)
	t.Setenv("DB_MAX_IDLE_CONNS", maxIdle)
	t.Setenv("DB_CONN_MAX_LIFETIME", lifetime)
}

func TestDBPoolConfigDefaults(t *testing.T) {
	setDBPoolEnv(t, "", "", "")
	got, err := dbPoolConfigFromEnv()
	if err != nil {
		t.Fatalf("dbPoolConfigFromEnv() error = %v", err)
	}
	want := dbPoolConfig{
		MaxOpenConns:    10,
		MaxIdleConns:    10,
		ConnMaxLifetime: 5 * time.Minute,
	}
	if got != want {
		t.Fatalf("dbPoolConfigFromEnv() = %+v, want %+v", got, want)
	}
}

func TestDBPoolConfigOverrides(t *testing.T) {
	setDBPoolEnv(t, " 20 ", " 4 ", " 2m ")
	got, err := dbPoolConfigFromEnv()
	if err != nil {
		t.Fatalf("dbPoolConfigFromEnv() error = %v", err)
	}
	want := dbPoolConfig{
		MaxOpenConns:    20,
		MaxIdleConns:    4,
		ConnMaxLifetime: 2 * time.Minute,
	}
	if got != want {
		t.Fatalf("dbPoolConfigFromEnv() = %+v, want %+v", got, want)
	}
}

func TestDBPoolConfigIdleDefaultsToMaxOpen(t *testing.T) {
	setDBPoolEnv(t, "15", "", "")
	got, err := dbPoolConfigFromEnv()
	if err != nil {
		t.Fatalf("dbPoolConfigFromEnv() error = %v", err)
	}
	if got.MaxOpenConns != 15 || got.MaxIdleConns != 15 {
		t.Fatalf("got maxOpen=%d maxIdle=%d, want 15/15", got.MaxOpenConns, got.MaxIdleConns)
	}
}

func TestDBPoolConfigIdleClampedToMaxOpen(t *testing.T) {
	setDBPoolEnv(t, "8", "100", "")
	got, err := dbPoolConfigFromEnv()
	if err != nil {
		t.Fatalf("dbPoolConfigFromEnv() error = %v", err)
	}
	if got.MaxIdleConns != 8 {
		t.Fatalf("MaxIdleConns = %d, want 8", got.MaxIdleConns)
	}
}

func TestDBPoolConfigIdleZeroAllowed(t *testing.T) {
	setDBPoolEnv(t, "8", "0", "")
	got, err := dbPoolConfigFromEnv()
	if err != nil {
		t.Fatalf("dbPoolConfigFromEnv() error = %v", err)
	}
	if got.MaxIdleConns != 0 {
		t.Fatalf("MaxIdleConns = %d, want 0", got.MaxIdleConns)
	}
}

func TestDBPoolConfigInvalid(t *testing.T) {
	tests := []struct {
		name     string
		maxOpen  string
		maxIdle  string
		lifetime string
		wantErr  string
	}{
		{name: "max open not a number", maxOpen: "abc", wantErr: "DB_MAX_OPEN_CONNS"},
		{name: "max open zero", maxOpen: "0", wantErr: "DB_MAX_OPEN_CONNS"},
		{name: "max open negative", maxOpen: "-1", wantErr: "DB_MAX_OPEN_CONNS"},
		{name: "max idle not a number", maxIdle: "abc", wantErr: "DB_MAX_IDLE_CONNS"},
		{name: "max idle negative", maxIdle: "-1", wantErr: "DB_MAX_IDLE_CONNS"},
		{name: "lifetime not a duration", lifetime: "soon", wantErr: "DB_CONN_MAX_LIFETIME"},
		{name: "lifetime zero", lifetime: "0s", wantErr: "DB_CONN_MAX_LIFETIME"},
		{name: "lifetime negative", lifetime: "-5m", wantErr: "DB_CONN_MAX_LIFETIME"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setDBPoolEnv(t, tt.maxOpen, tt.maxIdle, tt.lifetime)
			_, err := dbPoolConfigFromEnv()
			if err == nil {
				t.Fatalf("dbPoolConfigFromEnv() error = nil, want error mentioning %s", tt.wantErr)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("error %q should mention %s", err, tt.wantErr)
			}
		})
	}
}
