package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata"

	_ "github.com/lib/pq"
	"github.com/rmarken5/mini-score/service/cmd/internal"
	"github.com/rmarken5/mini-score/service/internal/nfl/logic/scheduler/controller"
	"github.com/rs/zerolog"
)

const dateLayout = "2006-01-02"

type backfillConfig struct {
	from    time.Time
	to      time.Time
	workers int
	dryRun  bool
}

func main() {
	loc := easternLocation()
	cfg, err := parseBackfillFlags(os.Args[1:], time.Now(), loc)
	if err != nil {
		fmt.Fprintf(os.Stderr, "nflbackfill: %v\n", err)
		os.Exit(2)
	}

	logger := zerolog.New(os.Stderr).With().Timestamp().Str("service", "nflbackfill").Logger()
	db := internal.MustConnectDatabase(logger)
	defer func() {
		if err := db.Close(); err != nil {
			logger.Error().Err(err).Msg("closing database connection")
		}
	}()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logic := controller.NewLogic(logger, db)
	logic.DryRun = cfg.dryRun
	summary, backfillErr := logic.Backfill(ctx, cfg.from, cfg.to, cfg.workers)
	writeBackfillSummary(os.Stdout, summary, cfg.dryRun)
	if backfillErr != nil {
		fmt.Fprintf(os.Stderr, "nflbackfill: %v\n", backfillErr)
		os.Exit(1)
	}
}

func easternLocation() *time.Location {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		return time.FixedZone("EST", -5*60*60)
	}
	return loc
}

func parseBackfillFlags(args []string, now time.Time, loc *time.Location) (backfillConfig, error) {
	if loc == nil {
		loc = easternLocation()
	}
	fs := flag.NewFlagSet("nflbackfill", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fromRaw := fs.String("from", "", "first date to backfill (YYYY-MM-DD, required)")
	toRaw := fs.String("to", "", "last date to backfill (YYYY-MM-DD, default today in America/New_York)")
	workers := fs.Int("workers", 4, "concurrent scoreboard fetches (1-8)")
	dryRun := fs.Bool("dry-run", false, "fetch and validate without writing to the database")
	if err := fs.Parse(args); err != nil {
		return backfillConfig{}, err
	}
	if fs.NArg() > 0 {
		return backfillConfig{}, fmt.Errorf("unexpected positional arguments: %v", fs.Args())
	}
	if *fromRaw == "" {
		return backfillConfig{}, errors.New("--from is required (YYYY-MM-DD)")
	}
	from, err := time.ParseInLocation(dateLayout, *fromRaw, loc)
	if err != nil {
		return backfillConfig{}, fmt.Errorf("invalid --from %q: expected YYYY-MM-DD", *fromRaw)
	}
	toValue := *toRaw
	if toValue == "" {
		toValue = now.In(loc).Format(dateLayout)
	}
	to, err := time.ParseInLocation(dateLayout, toValue, loc)
	if err != nil {
		return backfillConfig{}, fmt.Errorf("invalid --to %q: expected YYYY-MM-DD", toValue)
	}
	if from.After(to) {
		return backfillConfig{}, fmt.Errorf("--from %s is after --to %s", *fromRaw, toValue)
	}
	if *workers < 1 || *workers > 8 {
		return backfillConfig{}, fmt.Errorf("--workers must be between 1 and 8, got %d", *workers)
	}
	return backfillConfig{from: from, to: to, workers: *workers, dryRun: *dryRun}, nil
}

func writeBackfillSummary(w io.Writer, summary controller.BackfillSummary, dryRun bool) {
	mode := ""
	if dryRun {
		mode = " (dry run)"
	}
	_, _ = fmt.Fprintf(w, "NFL backfill summary%s\n", mode)
	_, _ = fmt.Fprintf(w, "  dates scanned:         %d\n", summary.DatesScanned)
	_, _ = fmt.Fprintf(w, "  events seen:           %d\n", summary.EventsSeen)
	_, _ = fmt.Fprintf(w, "  final games:           %d\n", summary.FinalGames)
	_, _ = fmt.Fprintf(w, "  games inserted:        %d\n", summary.GamesInserted)
	_, _ = fmt.Fprintf(w, "  games updated:         %d\n", summary.GamesUpdated)
	_, _ = fmt.Fprintf(w, "  games unchanged:       %d\n", summary.GamesUnchanged)
	_, _ = fmt.Fprintf(w, "  non-final skipped:     %d\n", summary.NonFinalSkipped)
	_, _ = fmt.Fprintf(w, "  unknown-team skipped:  %d\n", summary.UnknownTeamSkipped)
	_, _ = fmt.Fprintf(w, "  quarter rows prepared: %d\n", summary.QuarterRowsPrepared)
	_, _ = fmt.Fprintf(w, "  errors:                %d\n", len(summary.Errors))
	for _, message := range summary.Errors {
		_, _ = fmt.Fprintf(w, "    - %s\n", message)
	}
}
