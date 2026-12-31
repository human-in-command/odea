package keyfingerprint

import (
	"crypto/sha256"
	"encoding/hex"
)

type formula struct{ hashed, identity string }

var formulas = map[string]formula{
	"anthropic":  {hashed: "odea:anthropic:api:v1:", identity: "anthropic:api:"},
	"google":     {hashed: "odea:google:api:v1:", identity: "google:api:"},
	"openrouter": {identity: "openrouter:key:"},
	"mistral":    {identity: "mistral:key:"},
}

func Identity(provider, key string) (identity string, ok bool) {
	rule, ok := formulas[provider]
	if !ok || key == "" {
		return "", false
	}
	sum := sha256.Sum256([]byte(rule.hashed + key))
	return rule.identity + hex.EncodeToString(sum[:8]), true
}

func Known(provider string) bool {
	_, ok := formulas[provider]
	return ok
}
