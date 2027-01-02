//go:build !linux

package main

import "log/slog"

func setProcessNonDumpable() error {
	return nil
}

func hardenProcess(_ *slog.Logger) {}
