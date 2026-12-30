package internal

import (
	"fmt"
	"github.com/jmoiron/sqlx"
	"github.com/rs/zerolog"
	"net"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	dbConnectAttempts   = 10
	dbConnectRetryDelay = 2 * time.Second
)

// connectionString builds a lib/pq connection URL from the POSTGRES_* environment
// variables. Required variables are POSTGRES_USER, POSTGRES_PASSWORD,
// POSTGRES_DATABASE, POSTGRES_HOST, POSTGRES_PORT, and POSTGRES_SSL_MODE.
// POSTGRES_OPTION is optional.
func connectionString() (string, error) {
	user := os.Getenv("POSTGRES_USER")
	password := os.Getenv("POSTGRES_PASSWORD")
	database := os.Getenv("POSTGRES_DATABASE")
	host := os.Getenv("POSTGRES_HOST")
	port := os.Getenv("POSTGRES_PORT")
	sslMode := os.Getenv("POSTGRES_SSL_MODE")
	options := os.Getenv("POSTGRES_OPTION")

	required := []struct {
		name string
		val  string
	}{
		{name: "POSTGRES_USER", val: user},
		{name: "POSTGRES_PASSWORD", val: password},
		{name: "POSTGRES_DATABASE", val: database},
		{name: "POSTGRES_HOST", val: host},
		{name: "POSTGRES_PORT", val: port},
		{name: "POSTGRES_SSL_MODE", val: sslMode},
	}

	var missing []string
	for _, req := range required {
		if strings.TrimSpace(req.val) == "" {
			missing = append(missing, req.name)
		}
	}
	if len(missing) > 0 {
		return "", fmt.Errorf("missing required environment variables: %s", strings.Join(missing, ", "))
	}

	query := url.Values{}
	query.Set("sslmode", sslMode)
	if options != "" {
		query.Set("options", options)
	}

	u := &url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(user, password),
		Host:     net.JoinHostPort(host, port),
		Path:     "/" + database,
		RawQuery: query.Encode(),
	}

	return u.String(), nil
}

func MustConnectDatabase(logger zerolog.Logger) *sqlx.DB {
	connStr, err := connectionString()
	if err != nil {
		logger.Fatal().Err(err).Msg("invalid database configuration")
	}

	// Create the connection pool, retrying while Postgres starts up.
	var db *sqlx.DB
	for attempt := 1; attempt <= dbConnectAttempts; attempt++ {
		db, err = sqlx.Connect("postgres", connStr)
		if err == nil {
			break
		}
		logger.Warn().
			Err(err).
			Int("attempt", attempt).
			Int("max_attempts", dbConnectAttempts).
			Msg("unable to connect to database; retrying")
		if attempt < dbConnectAttempts {
			time.Sleep(dbConnectRetryDelay)
		}
	}
	if err != nil {
		logger.Fatal().Err(err).Msg("error opening database connection")
	}

	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(25)
	db.SetConnMaxLifetime(5 * time.Minute)

	return db
}
