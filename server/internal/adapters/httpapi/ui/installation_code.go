package ui

import (
	"crypto/rand"
	"math/big"
	"strings"

	"odea/server/internal/adapters/httpapi/httpx"
)

func GenerateInstallationCode() (displayCode, normalizedCode string, err error) {
	maxIdx := big.NewInt(int64(len(httpx.InstallCodeAlphabet)))
	buf := make([]byte, httpx.InstallCodeLength)
	for i := range buf {
		n, randErr := rand.Int(rand.Reader, maxIdx)
		if randErr != nil {
			return "", "", randErr
		}
		buf[i] = httpx.InstallCodeAlphabet[n.Int64()]
	}
	normalized := string(buf)
	return normalized[:4] + "-" + normalized[4:], normalized, nil
}

func (h *Handler) PublishedPublicKey() string {
	if h.deps.ReadOnboardingManifest == nil {
		return ""
	}
	m, err := h.deps.ReadOnboardingManifest(h.deps.BinariesDir)
	if err != nil || m == nil {
		return ""
	}
	return strings.TrimSpace(m.PublicKey)
}

func (h *Handler) ServedVersionForMachine(machineName string) string {
	if h.deps.ReadOnboardingManifest != nil {
		m, err := h.deps.ReadOnboardingManifest(h.deps.BinariesDir)
		if err == nil && m != nil {
			if len(m.Machines) > 0 {
				allowed := false
				for _, allowedName := range m.Machines {
					if allowedName == machineName {
						allowed = true
						break
					}
				}
				if !allowed {
					return ""
				}
			}
			if v := strings.TrimSpace(m.Version); v != "" {
				return v
			}
		}
	}
	if v := strings.TrimSpace(h.deps.Version); v != "" && v != "dev" {
		return v
	}
	return ""
}
