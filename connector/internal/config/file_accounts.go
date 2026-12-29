package config

// Decoding of the `accounts` section of config.json.

import (
	"bytes"
	"encoding/json"
)

func decodeAccountMap(raw json.RawMessage) map[string]*AccountConfig {
	if isNullJSON(raw) {
		return nil
	}
	obj, err := parseRawObject(raw)
	if err != nil {
		return nil
	}
	out := make(map[string]*AccountConfig, len(obj))
	for name, val := range obj {
		out[name] = decodeAccount(val)
	}
	return out
}

func decodeAccount(raw json.RawMessage) *AccountConfig {
	if isNullJSON(raw) {
		return nil
	}
	var b bool
	if json.Unmarshal(raw, &b) == nil {
		if !b {
			return &AccountConfig{Disabled: true}
		}
		return &AccountConfig{boolTrue: true}
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) > 0 && trimmed[0] == '[' {
		var items []json.RawMessage
		if json.Unmarshal(trimmed, &items) != nil {
			return nil
		}
		eps := make([]*AccountConfig, 0, len(items))
		for _, item := range items {
			if ep := decodeAccount(item); ep != nil {
				eps = append(eps, ep)
			}
		}
		return &AccountConfig{Endpoints: eps, sliceForm: true}
	}
	obj, err := parseRawObject(trimmed)
	if err != nil {
		return nil
	}
	return decodeAccountObject(obj)
}

func decodeAccountObject(obj map[string]json.RawMessage) *AccountConfig {
	known := map[string]bool{
		"label": true, "libelle": true, "tools": true, "outils": true,
		"credentials": true, "identifiants": true, "auth_file": true,
		"zcode_credentials": true, "identifiants_zcode": true,
		"config": true, "url": true, "quota_url": true, "enabled": true,
		"key_file": true, "cle_fichier": true, "key_files": true, "token_file": true,
		"env_var": true, "env_file": true, "whitelist": true,
		"binary": true, "binaire": true, "base_url": true, "status_url": true,
		"provider_id": true, "account_key": true, "key": true, "cold_start_margin_s": true,
		"endpoints": true,
	}
	a := &AccountConfig{Extra: copyExtra(obj, known)}
	decodeAccountStrings(a, obj)
	_, english := obj["key_file"]
	_, legacy := obj["cle_fichier"]
	a.legacyKeyFile = legacy && !english
	if v, ok := pickKey(obj, "tools", "outils"); ok {
		a.Tools, _ = decodeScalarSlice(v)
	}
	if v, ok := obj["enabled"]; ok {
		if en, okB := decodeFlexBool(v); okB {
			a.Enabled = &en
		}
	}
	if v, ok := obj["whitelist"]; ok {
		a.Whitelist, _ = decodeScalarSlice(v)
	}
	if v, ok := obj["cold_start_margin_s"]; ok {
		if f, okF := decodeFlexFloat(v); okF {
			a.ColdStartMarginS = &f
		}
	}
	if rawKeyFiles, ok := obj["key_files"]; ok && !isNullJSON(rawKeyFiles) {
		var items []json.RawMessage
		if json.Unmarshal(rawKeyFiles, &items) == nil {
			for _, item := range items {
				if entry := decodeKeyFileEntry(item); entry != nil {
					a.KeyFiles = append(a.KeyFiles, entry)
				}
			}
		}
	}
	if v, ok := obj["endpoints"]; ok && !isNullJSON(v) {
		var items []json.RawMessage
		if json.Unmarshal(v, &items) == nil {
			for _, item := range items {
				if ep := decodeAccount(item); ep != nil {
					a.Endpoints = append(a.Endpoints, ep)
				}
			}
		}
	}
	return a
}

func decodeAccountStrings(a *AccountConfig, obj map[string]json.RawMessage) {
	pairs := []struct {
		dst  *string
		keys []string
	}{
		{&a.Label, []string{"label", "libelle"}},
		{&a.Credentials, []string{"credentials", "identifiants"}},
		{&a.AuthFile, []string{"auth_file"}},
		{&a.ZCodeCredentials, []string{"zcode_credentials", "identifiants_zcode"}},
		{&a.Config, []string{"config"}},
		{&a.URL, []string{"url"}},
		{&a.QuotaURL, []string{"quota_url"}},
		{&a.KeyFile, []string{"key_file", "cle_fichier"}},
		{&a.TokenFile, []string{"token_file"}},
		{&a.EnvVar, []string{"env_var"}},
		{&a.EnvFile, []string{"env_file"}},
		{&a.Binary, []string{"binary", "binaire"}},
		{&a.BaseURL, []string{"base_url"}},
		{&a.StatusURL, []string{"status_url"}},
		{&a.ProviderID, []string{"provider_id"}},
		{&a.AccountKey, []string{"account_key", "key"}},
	}
	for _, p := range pairs {
		if v, ok := pickKey(obj, p.keys...); ok {
			*p.dst, _ = decodeFlexString(v)
		}
	}
}

func decodeKeyFileEntry(raw json.RawMessage) *AccountConfig {
	if isNullJSON(raw) {
		return nil
	}
	var path string
	if json.Unmarshal(raw, &path) == nil {
		if path == "" {
			return nil
		}
		return &AccountConfig{KeyFile: path, stringForm: true}
	}
	return decodeAccount(raw)
}
