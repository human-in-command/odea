package domain

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

type releaseVersion struct {
	numbers    [3]int
	prerelease bool
}

func parseReleaseVersion(raw string) (releaseVersion, bool) {
	text, _, _ := strings.Cut(strings.TrimPrefix(strings.TrimSpace(raw), "v"), "+")
	core, suffix, prerelease := strings.Cut(text, "-")
	parts := strings.Split(core, ".")
	if len(parts) != 3 || (prerelease && suffix == "") {
		return releaseVersion{}, false
	}
	version := releaseVersion{prerelease: prerelease}
	for i, part := range parts {
		number, err := strconv.ParseUint(part, 10, 31)
		if err != nil {
			return releaseVersion{}, false
		}
		version.numbers[i] = int(number)
	}
	return version, true
}

func (s releaseVersion) newerThan(running releaseVersion) bool {
	for i := range s.numbers {
		if s.numbers[i] != running.numbers[i] {
			return s.numbers[i] > running.numbers[i]
		}
	}
	return running.prerelease
}

type PublishedRelease struct {
	Version     string    `json:"version"`
	PublishedAt time.Time `json:"published_at"`
	NotesURL    string    `json:"notes_url"`
}

func NewStableRelease(tag string, prerelease bool, publishedAt time.Time, notesURL string) (PublishedRelease, error) {
	version, ok := parseReleaseVersion(tag)
	switch {
	case !ok:
		return PublishedRelease{}, fmt.Errorf("release tag %q is not a version: %w", tag, ErrInvalidInput)
	case prerelease || version.prerelease:
		return PublishedRelease{}, fmt.Errorf("release %q is a pre-release: %w", tag, ErrInvalidInput)
	case publishedAt.IsZero():
		return PublishedRelease{}, fmt.Errorf("release %q has no publication date: %w", tag, ErrInvalidInput)
	case !strings.HasPrefix(notesURL, "https://"):
		return PublishedRelease{}, fmt.Errorf("release %q has no https link to its notes: %w", tag, ErrInvalidInput)
	}
	return PublishedRelease{
		Version:     strings.TrimPrefix(strings.TrimSpace(tag), "v"),
		PublishedAt: publishedAt.UTC(),
		NotesURL:    notesURL,
	}, nil
}
