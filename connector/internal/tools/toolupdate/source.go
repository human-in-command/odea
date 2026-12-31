package toolupdate

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"odea/shared/apiv3"
	"strings"
	"time"
)

const (
	NPMRegistry  = "https://registry.npmjs.org"
	maxAnswer    = 1 << 20
	fetchTimeout = 15 * time.Second
)

type Fetch func(url string) ([]byte, error)

func Get(url string) ([]byte, error) {
	client := &http.Client{Timeout: fetchTimeout}
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s answered %d", url, resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxAnswer))
}

func NPMVersion(fetch Fetch, pkg, tag string) (string, error) {
	raw, err := fetch(NPMRegistry + "/" + pkg + "/" + tag)
	if err != nil {
		return "", err
	}
	var answer struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(raw, &answer); err != nil {
		return "", fmt.Errorf("unreadable answer about %s: %w", pkg, err)
	}
	return Version(answer.Version)
}

func Version(text string) (string, error) {
	text = strings.TrimSpace(text)
	if _, ok := apiv3.VersionNumbers(text); !ok {
		return "", fmt.Errorf("not a version: %.40q", text)
	}
	return text, nil
}

func Major(version string) (int, bool) {
	n, ok := apiv3.VersionNumbers(version)
	if !ok {
		return 0, false
	}
	return n[0], true
}

func Newer(candidate, current string) bool {
	return apiv3.NewerToolVersion(candidate, current)
}
