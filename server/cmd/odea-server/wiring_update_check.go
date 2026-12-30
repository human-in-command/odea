package main

import (
	"net/http"

	"odea/server/internal/adapters/github"
	workerapp "odea/server/internal/app/worker"
	"odea/server/internal/ports"
	workerports "odea/server/internal/ports/worker"
)

func wireUpdateCheck(worker *workerapp.Service, enabled bool, client *http.Client, shared ports.KVStore, clk ports.Clock, version string) *workerapp.UpdateChecker {
	var source workerports.ReleaseSource
	if enabled {
		source = github.NewReleases(client)
	}
	checker := workerapp.NewUpdateChecker(source, shared, clk, version)
	worker.SetUpdateChecker(checker)
	return checker
}
