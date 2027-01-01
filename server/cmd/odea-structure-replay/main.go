package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

type config struct {
	structurePath string
	mappingPath   string
	postgresDSN   string
	since         time.Time
	until         time.Time
}

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()
	if err := run(ctx, os.Args[1:], os.Getenv, os.Stdout, os.Stderr); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintf(os.Stderr, "odea-structure-replay: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) error {
	settings, err := readConfig(args, getenv, time.Now(), stderr)
	if err != nil {
		return err
	}
	plan, mapping, err := readFiles(settings)
	if err != nil {
		return err
	}
	pool, err := postgres.NewPool(ctx, settings.postgresDSN)
	if err != nil {
		return fmt.Errorf("open the database: %w", err)
	}
	defer pool.Close()
	codes := slices.Sorted(maps.Keys(mapping.Sessions))
	activity, err := postgres.NewStructureReplayRepo(pool).RecordedActivity(ctx, codes, settings.since, settings.until)
	if err != nil {
		return fmt.Errorf("read the activity: %w", err)
	}
	report, refusal := domain.ReplayStructure(plan, mapping, activity)
	if refusal != nil {
		return refusedFile(settings.mappingPath, refusal)
	}
	return writeReport(stdout, report)
}

func readConfig(args []string, getenv func(string) string, now time.Time, stderr io.Writer) (config, error) {
	flags := flag.NewFlagSet("odea-structure-replay", flag.ContinueOnError)
	flags.SetOutput(stderr)
	var settings config
	flags.StringVar(&settings.structurePath, "structure", "", "Structure file (JSON) whose plan is replayed")
	flags.StringVar(&settings.mappingPath, "mapping", "", `Mapping file (JSON): {"sessions": {"<code>": "<seat>"}, "threads": {"<number>": "<thread or template>"}}`)
	flags.StringVar(&settings.postgresDSN, "postgres", getenv("ODEA_DATABASE_URL"), "PostgreSQL connection URL (defaults to ODEA_DATABASE_URL), only read")
	since := flags.String("since", "", "Start of the period: 2026-12-01 or 2026-12-01T09:00:00Z")
	until := flags.String("until", "", "End of the period, not included (defaults to now)")
	if err := flags.Parse(args); err != nil {
		return config{}, err
	}
	for _, required := range []struct{ name, value string }{
		{"--structure", settings.structurePath}, {"--mapping", settings.mappingPath},
		{"--postgres", settings.postgresDSN}, {"--since", *since},
	} {
		if strings.TrimSpace(required.value) == "" {
			return config{}, fmt.Errorf("%s is required", required.name)
		}
	}
	var err error
	if settings.since, err = readMoment("--since", *since); err != nil {
		return config{}, err
	}
	settings.until = now.UTC()
	if *until != "" {
		if settings.until, err = readMoment("--until", *until); err != nil {
			return config{}, err
		}
	}
	if !settings.since.Before(settings.until) {
		return config{}, errors.New("--since must come before --until")
	}
	return settings, nil
}

func readMoment(name, text string) (time.Time, error) {
	for _, layout := range []string{time.DateOnly, time.RFC3339} {
		if moment, err := time.Parse(layout, text); err == nil {
			return moment.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("%s %q is neither a date (2026-12-01) nor a moment (2026-12-01T09:00:00Z)", name, text)
}

func readFiles(settings config) (domain.StructurePlan, domain.StructureReplayMapping, error) {
	var (
		plan    domain.StructurePlan
		mapping domain.StructureReplayMapping
	)
	text, err := os.ReadFile(settings.structurePath)
	if err != nil {
		return plan, mapping, fmt.Errorf("read the structure: %w", err)
	}
	structure, refusal := domain.ReadStructureText(text)
	if refusal == nil {
		refusal = domain.ValidateStructurePlan(structure.Plan)
	}
	if refusal != nil {
		return plan, mapping, refusedFile(settings.structurePath, refusal)
	}
	if text, err = os.ReadFile(settings.mappingPath); err != nil {
		return plan, mapping, fmt.Errorf("read the mapping: %w", err)
	}
	if mapping, refusal = domain.ReadStructureReplayMapping(text, structure.Plan); refusal != nil {
		return plan, mapping, refusedFile(settings.mappingPath, refusal)
	}
	return structure.Plan, mapping, nil
}

func refusedFile(path string, refusal *domain.Refusal) error {
	return fmt.Errorf("%s: %s %s", path, refusal.Why, refusal.WhatToDo)
}
