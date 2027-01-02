package localserver

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	DefaultReleasesBaseURL = "https://github.com/human-in-command/odea/releases"
	MaxManifestBytes       = 1 << 20
	MaxSignatureBytes      = 4096
	MaxArchiveBytes        = 512 << 20
	MaxRedirects           = 5
)

type ReleaseFetcher struct {
	Client *http.Client
}

func ValidateReleaseURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return DefaultReleasesBaseURL, nil
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("invalid release URL %q: %w", raw, err)
	}
	if parsed.User != nil {
		return "", fmt.Errorf("release URL %q must not embed credentials", raw)
	}
	host := parsed.Hostname()
	if host == "" {
		return "", fmt.Errorf("release URL %q is missing a host", raw)
	}
	switch strings.ToLower(parsed.Scheme) {
	case "https":
		return strings.TrimRight(trimmed, "/"), nil
	case "http":
		if !isLoopbackHost(host) {
			return "", fmt.Errorf("release URL %q must use https:// (plain http:// is allowed only on loopback)", raw)
		}
		return strings.TrimRight(trimmed, "/"), nil
	default:
		return "", fmt.Errorf("release URL %q uses unsupported scheme %q (expected https)", raw, parsed.Scheme)
	}
}

func NewReleaseHTTPClient(transport http.RoundTripper, timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = 10 * time.Minute
	}
	return &http.Client{
		Transport: transport,
		Timeout:   timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= MaxRedirects {
				return fmt.Errorf("stopped after %d redirects", MaxRedirects)
			}
			if _, err := ValidateReleaseURL(req.URL.String()); err != nil {
				return fmt.Errorf("redirect refused: %w", err)
			}
			if len(via) > 0 && strings.EqualFold(via[len(via)-1].URL.Scheme, "https") && !strings.EqualFold(req.URL.Scheme, "https") {
				return fmt.Errorf("redirect refused: downgrade from https to %s (%s)", req.URL.Scheme, req.URL.Host)
			}
			return nil
		},
	}
}

func NormalizeVersionTag(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(trimmed, "v") {
		return trimmed
	}
	return "v" + trimmed
}

func ReleaseManifestURLs(baseURL, versionTag string) (string, string) {
	cleanBase := strings.TrimRight(baseURL, "/")
	if versionTag == "" {
		return cleanBase + "/latest/download/release-manifest.json", cleanBase + "/latest/download/release-manifest.json.sig"
	}
	return cleanBase + "/download/" + url.PathEscape(versionTag) + "/release-manifest.json",
		cleanBase + "/download/" + url.PathEscape(versionTag) + "/release-manifest.json.sig"
}

func TagAssetURL(baseURL, tag, filename string) string {
	cleanBase := strings.TrimRight(baseURL, "/")
	return cleanBase + "/download/" + url.PathEscape(tag) + "/" + url.PathEscape(filename)
}

func (f ReleaseFetcher) httpClient() *http.Client {
	if f.Client != nil {
		return f.Client
	}
	return NewReleaseHTTPClient(nil, 10*time.Minute)
}

func (f ReleaseFetcher) FetchBounded(ctx context.Context, rawURL string, maxBytes int64) ([]byte, error) {
	if _, err := ValidateReleaseURL(rawURL); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, fmt.Errorf("build request %s: %w", rawURL, err)
	}
	resp, err := f.httpClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch %s: %w", rawURL, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch %s: HTTP %d", rawURL, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", rawURL, err)
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("response from %s exceeds maximum size (%d bytes)", rawURL, maxBytes)
	}
	return data, nil
}

func (f ReleaseFetcher) DownloadVerifiedFile(ctx context.Context, rawURL, destPath string, expectedSize int64, expectedSHA256 string) error {
	if _, err := ValidateReleaseURL(rawURL); err != nil {
		return err
	}
	if expectedSize <= 0 || expectedSize > MaxArchiveBytes {
		return fmt.Errorf("invalid expected archive size %d", expectedSize)
	}
	if !isHexString(expectedSHA256, 64) {
		return errors.New("invalid expected archive sha256")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return fmt.Errorf("build download request %s: %w", rawURL, err)
	}
	resp, err := f.httpClient().Do(req)
	if err != nil {
		return fmt.Errorf("download %s: %w", rawURL, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: HTTP %d", rawURL, resp.StatusCode)
	}
	if err := os.MkdirAll(filepath.Dir(destPath), 0o700); err != nil {
		return err
	}
	tmpFile, err := os.CreateTemp(filepath.Dir(destPath), ".download-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmpFile.Name()
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.Remove(tmpPath)
		}
	}()

	hasher := sha256.New()
	written, copyErr := io.Copy(io.MultiWriter(tmpFile, hasher), io.LimitReader(resp.Body, expectedSize+1))
	closeErr := tmpFile.Close()
	if copyErr != nil {
		return fmt.Errorf("write %s: %w", destPath, copyErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close %s: %w", destPath, closeErr)
	}
	if written != expectedSize {
		return fmt.Errorf("downloaded %s: size mismatch (%d bytes, expected %d)", rawURL, written, expectedSize)
	}
	actualSHA := hex.EncodeToString(hasher.Sum(nil))
	if actualSHA != expectedSHA256 {
		return fmt.Errorf("downloaded %s: sha256 mismatch (%s, expected %s)", rawURL, actualSHA, expectedSHA256)
	}
	if err := os.Chmod(tmpPath, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, destPath); err != nil {
		return err
	}
	cleanupTmp = false
	return nil
}
