package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"odea/server/internal/adapters/postgres"
	authapp "odea/server/internal/app/auth"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

const recoverCommand = "recover"

const (
	recoverDone      = 0
	recoverRefused   = 1
	recoverBadConfig = 2
)

const placeholderAddress = "https://YOUR-ODEA-ADDRESS"

type recoverLink func(ctx context.Context, cfg config, login string) (authapp.CreatedAccessLink, error)

func runRecover(ctx context.Context, args []string, getenv func(string) string, recoverAccount recoverLink, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("odea-server recover", flag.ContinueOnError)
	flags.SetOutput(stderr)
	login := flags.String("login", "", "login of the administrator account to recover")
	if err := flags.Parse(args); err != nil {
		return recoverBadConfig
	}
	if strings.TrimSpace(*login) == "" || flags.NArg() > 0 {
		_, _ = fmt.Fprintln(stderr, "usage: odea-server recover --login <login>")
		return recoverBadConfig
	}
	cfg, err := parseConfig(nil, getenv)
	if err == nil && cfg.DatabaseURL == "" {
		err = errors.New("ODEA_DATABASE_URL is not set")
	}
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "invalid server configuration:", err)
		return recoverBadConfig
	}
	created, err := recoverAccount(ctx, cfg, *login)
	var refusal *domain.Refusal
	if errors.As(err, &refusal) {
		_, _ = fmt.Fprintln(stderr, refusal.Why, refusal.WhatToDo)
		return recoverRefused
	}
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "recover:", err)
		return recoverRefused
	}
	base := cfg.PublicURL
	if base == "" {
		base = placeholderAddress
	}
	_, _ = fmt.Fprintf(stdout, "One-time access link for %s, valid for %d hours:\n\n%s/#access=%s\n\n",
		created.Login, int(domain.AccessLinkTTL.Hours()), base, created.Token)
	if cfg.PublicURL == "" {
		_, _ = fmt.Fprintf(stdout, "ODEA_PUBLIC_URL is not set: replace %s with the address you open Odea at.\n", placeholderAddress)
	}
	return recoverDone
}

func recoverFromDatabase(ctx context.Context, cfg config, login string) (authapp.CreatedAccessLink, error) {
	pool, err := postgres.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return authapp.CreatedAccessLink{}, fmt.Errorf("connect database: %w", err)
	}
	defer pool.Close()
	repo := postgres.NewAuthRepo(pool)
	service := authapp.NewService(postgres.NewTxManager(pool), authapp.Stores{
		Users: repo, AccountStates: repo, AccessLinks: repo, AccessLinkAudit: repo,
	}, ports.RealClock{})
	return service.RecoverAccessLink(ctx, login)
}
