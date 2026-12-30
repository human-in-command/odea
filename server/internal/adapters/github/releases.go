package github

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"odea/server/internal/domain"
	workerports "odea/server/internal/ports/worker"
)

const LatestReleaseURL = "https://api.github.com/repos/human-in-command/odea/releases/latest"

const (
	requestTimeout = 10 * time.Second
	maxAnswerBytes = 1 << 20
)

type Releases struct{ client *http.Client }

var _ workerports.ReleaseSource = (*Releases)(nil)

func NewReleases(client *http.Client) *Releases { return &Releases{client: client} }

type releaseAnswer struct {
	TagName     string    `json:"tag_name"`
	HTMLURL     string    `json:"html_url"`
	PublishedAt time.Time `json:"published_at"`
	Draft       bool      `json:"draft"`
	Prerelease  bool      `json:"prerelease"`
}

func (r *Releases) LatestRelease(ctx context.Context) (domain.PublishedRelease, error) {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, LatestReleaseURL, nil)
	if err != nil {
		return domain.PublishedRelease{}, fmt.Errorf("build release request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := r.client.Do(req)
	if err != nil {
		return domain.PublishedRelease{}, fmt.Errorf("read latest release: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return domain.PublishedRelease{}, fmt.Errorf("read latest release: status %d", resp.StatusCode)
	}
	var answer releaseAnswer
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxAnswerBytes)).Decode(&answer); err != nil {
		return domain.PublishedRelease{}, fmt.Errorf("decode latest release: %w", err)
	}
	return domain.NewStableRelease(answer.TagName, answer.Draft || answer.Prerelease, answer.PublishedAt, answer.HTMLURL)
}
