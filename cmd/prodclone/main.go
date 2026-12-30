// Command prodclone turns a verified production backup into frozen, offline
// sandbox databases for one week: a before-game view, a during-game view, and
// the settled after view.
//
// It never calls a provider and never writes to the source backup.
//
//	go run ./cmd/prodclone \
//	  -src data/prod-clone/prod-2026-12-29.db \
//	  -week 2026216 \
//	  -out data/prod-clone/week-2026216
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/rs/zerolog"

	"github.com/kalverra/parlay-club/internal/prodclone"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "prodclone: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	var (
		source = flag.String("src", "", "path to a verified production backup (required)")
		out    = flag.String("out", "", "directory for the stage databases (required)")
		week   = flag.Int64("week", 0, "week ID to rewind, such as 2026216 (required)")
		before = flag.String("before", "", "stage clock for the before view (RFC 3339); derived when empty")
		during = flag.String("during", "", "stage clock for the during view (RFC 3339); derived when empty")
		after  = flag.String("after", "", "stage clock for the after view (RFC 3339); derived when empty")
	)
	flag.Parse()

	opts := prodclone.Options{
		Source: strings.TrimSpace(*source),
		OutDir: strings.TrimSpace(*out),
		WeekID: *week,
		Logger: zerolog.New(zerolog.ConsoleWriter{Out: os.Stderr, TimeFormat: time.TimeOnly}),
	}
	for _, stage := range []struct {
		raw   string
		into  *time.Time
		label string
	}{
		{*before, &opts.Before, "before"},
		{*during, &opts.During, "during"},
		{*after, &opts.After, "after"},
	} {
		if strings.TrimSpace(stage.raw) == "" {
			continue
		}
		parsed, err := time.Parse(time.RFC3339, stage.raw)
		if err != nil {
			return fmt.Errorf("-%s: %w", stage.label, err)
		}
		*stage.into = parsed.UTC()
	}

	report, err := prodclone.Build(context.Background(), opts)
	if err != nil {
		return err
	}
	return printReport(os.Stdout, report)
}

// printReport writes what each stage holds and how to sign in as each person.
func printReport(out io.Writer, report prodclone.Report) error {
	var b strings.Builder

	fmt.Fprintf(&b, "week %d from %s\n\n", report.WeekID, report.Source)
	for _, stage := range report.Stages {
		fmt.Fprintf(&b, "%-7s %s", stage.Stage, stage.Now.Format(time.RFC3339))
		fmt.Fprintf(&b, "  games: %d scheduled, %d live, %d final", stage.Scheduled, stage.Live, stage.Final)
		if stage.Live > 0 {
			fmt.Fprintf(&b, " (%d live clocks from prod snapshots, %d from the clock model)",
				stage.ProdClocks, stage.ModelClocks)
		}
		fmt.Fprintf(&b, "\n         slips %d, legs %d, odds rows %d, live snapshots %d\n",
			stage.Slips, stage.Legs, stage.OddsRows, stage.Snapshots)
		fmt.Fprintf(&b, "         %s\n", stage.Path)
	}

	b.WriteString("\nsign in with the dev form using these addresses:\n")
	for _, person := range report.People {
		fmt.Fprintf(&b, "  %-22s %s", person.Email, person.Name)
		if len(person.Groups) > 0 {
			fmt.Fprintf(&b, "  (%s)", strings.Join(person.Groups, ", "))
		}
		b.WriteString("\n")
	}

	if _, err := io.WriteString(out, b.String()); err != nil {
		return fmt.Errorf("write report: %w", err)
	}
	return nil
}
