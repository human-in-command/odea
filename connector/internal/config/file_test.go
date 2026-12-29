package config

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"
)

func TestDecodeConfigCanonicalEnglishKeys(t *testing.T) {
	raw := []byte(`{
		"url": "https://odea.example",
		"machine": "sentinel",
		"token_file": "/etc/odea/token",
		"publication_key": "pk-1",
		"publication_keys": ["pk-1", "pk-2"],
		"quotas_every_s": 900,
		"claude_stored_login_quota": false,
		"allowed_global_mcps": ["host-notify"],
		"delivery": false,
		"discovery": {
			"roots": ["/repos"],
			"depth": 4,
			"every_s": 120,
			"exclusions": ["node_modules"],
			"hidden": true,
			"sessions": false
		},
		"metrics": {"every_s": 45},
		"tools": {
			"claude-code": {
				"binary": "/usr/local/bin/claude",
				"repositories": {"repo": "/repos/app"},
				"models": ["claude-opus-5", {"id": "m", "label": "M", "default": true, "window": 50000}],
				"dead_after_min": 30,
				"permission": "acceptEdits",
				"env": {"FOO": "bar", "binaire": "kept"},
				"args": ["--verbose"],
				"allowed_global_mcps": []
			}
		},
		"accounts": {
			"zai": {
				"label": "Z.ai",
				"tools": ["zcode"],
				"zcode_credentials": "/home/u/.zcode/creds.json",
				"quota_url": "https://api.z.ai/quota"
			},
			"openrouter": {
				"key_file": "/home/u/.or_key"
			},
			"local": [
				{"base_url": "http://127.0.0.1:8080", "provider_id": "local-llm", "cold_start_margin_s": 45}
			]
		}
	}`)

	cfg, err := DecodeConfig(raw)
	if err != nil {
		t.Fatalf("DecodeConfig: %v", err)
	}
	if cfg.URL != "https://odea.example" || cfg.Machine != "sentinel" || cfg.TokenFile != "/etc/odea/token" {
		t.Fatalf("top-level strings = (%q, %q, %q)", cfg.URL, cfg.Machine, cfg.TokenFile)
	}
	if cfg.PublicationKey != "pk-1" || !reflect.DeepEqual(cfg.PublicationKeys, []string{"pk-1", "pk-2"}) {
		t.Fatalf("publication keys = (%q, %v)", cfg.PublicationKey, cfg.PublicationKeys)
	}
	if cfg.QuotasEveryS == nil || *cfg.QuotasEveryS != 900 {
		t.Fatalf("QuotasEveryS = %v", cfg.QuotasEveryS)
	}
	if cfg.ClaudeStoredLoginQuota == nil || *cfg.ClaudeStoredLoginQuota {
		t.Fatalf("ClaudeStoredLoginQuota = %v", cfg.ClaudeStoredLoginQuota)
	}
	if cfg.AllowedGlobalMCPs == nil || !reflect.DeepEqual(*cfg.AllowedGlobalMCPs, []string{"host-notify"}) {
		t.Fatalf("AllowedGlobalMCPs = %v", cfg.AllowedGlobalMCPs)
	}
	if cfg.Delivery == nil || *cfg.Delivery {
		t.Fatalf("Delivery = %v", cfg.Delivery)
	}
	if cfg.Discovery == nil || cfg.Discovery.Disabled || !reflect.DeepEqual(cfg.Discovery.Roots, []string{"/repos"}) ||
		cfg.Discovery.Depth == nil || *cfg.Discovery.Depth != 4 ||
		cfg.Discovery.EveryS == nil || *cfg.Discovery.EveryS != 120 ||
		cfg.Discovery.Hidden == nil || !*cfg.Discovery.Hidden ||
		cfg.Discovery.Sessions == nil || *cfg.Discovery.Sessions {
		t.Fatalf("Discovery = %+v", cfg.Discovery)
	}
	if cfg.Metrics == nil || cfg.Metrics.Disabled || cfg.Metrics.EveryS == nil || *cfg.Metrics.EveryS != 45 {
		t.Fatalf("Metrics = %+v", cfg.Metrics)
	}
	tc := cfg.ToolSection("claude-code")
	if tc == nil || tc.Binary != "/usr/local/bin/claude" || tc.Repositories["repo"] != "/repos/app" ||
		tc.DeadAfterMin == nil || *tc.DeadAfterMin != 30 || tc.Permission != "acceptEdits" ||
		tc.Env["binaire"] != "kept" || !reflect.DeepEqual(tc.Args, []string{"--verbose"}) ||
		tc.AllowedGlobalMCPs == nil || len(*tc.AllowedGlobalMCPs) != 0 {
		t.Fatalf("ToolConfig = %+v", tc)
	}
	if len(tc.Models) != 2 || !tc.Models[0].Bare || tc.Models[0].ID != "claude-opus-5" ||
		tc.Models[1].Bare || tc.Models[1].ID != "m" || tc.Models[1].Label != "M" ||
		!tc.Models[1].Default || tc.Models[1].Window != 50000 {
		t.Fatalf("Models = %+v", tc.Models)
	}
	zai := cfg.AccountSection("zai")
	if zai == nil || zai.Label != "Z.ai" || zai.ZCodeCredentials != "/home/u/.zcode/creds.json" {
		t.Fatalf("zai = %+v", zai)
	}
	or := cfg.AccountSection("openrouter")
	if or == nil || or.KeyFile != "/home/u/.or_key" {
		t.Fatalf("openrouter = %+v", or)
	}
	eps := cfg.AccountSection("local").LocalEndpoints()
	if len(eps) != 1 || eps[0].BaseURL != "http://127.0.0.1:8080" || eps[0].ProviderID != "local-llm" ||
		eps[0].ColdStartMarginS == nil || *eps[0].ColdStartMarginS != 45 {
		t.Fatalf("local endpoints = %+v", eps)
	}
}

func TestDecodeConfigLegacyFrenchKeys(t *testing.T) {
	raw := []byte(`{
		"url": "https://a",
		"outils": {
			"claude-code": {
				"binaire": "/b",
				"depots": {"depot": "/d"},
				"modeles": [{"id": "m", "libelle": "M", "defaut": true, "fenetre": 5}],
				"morte_apres_min": "45",
				"env": {"binaire": "kept"}
			}
		},
		"comptes": {
			"zai": {
				"libelle": "Z",
				"identifiants": "/id",
				"identifiants_zcode": "/v",
				"cle_fichier": "/kf",
				"binaire": "/zb",
				"outils": ["zcode"]
			}
		},
		"decouverte": {
			"racines": ["/r"],
			"profondeur": "2",
			"toutes_les_s": 90,
			"caches": true
		},
		"mesures": {"toutes_les_s": 60},
		"livraison": false,
		"cle_publication": "k",
		"cles_publication": ["k1", "k2"],
		"quotas_toutes_les_s": 900
	}`)

	cfg, err := DecodeConfig(raw)
	if err != nil {
		t.Fatalf("DecodeConfig: %v", err)
	}
	if cfg.PublicationKey != "k" || !reflect.DeepEqual(cfg.PublicationKeys, []string{"k1", "k2"}) {
		t.Fatalf("publication keys = (%q, %v)", cfg.PublicationKey, cfg.PublicationKeys)
	}
	if cfg.QuotasEveryS == nil || *cfg.QuotasEveryS != 900 {
		t.Fatalf("QuotasEveryS = %v", cfg.QuotasEveryS)
	}
	if cfg.Delivery == nil || *cfg.Delivery {
		t.Fatalf("Delivery = %v", cfg.Delivery)
	}
	if cfg.Discovery == nil || !reflect.DeepEqual(cfg.Discovery.Roots, []string{"/r"}) ||
		cfg.Discovery.Depth == nil || *cfg.Discovery.Depth != 2 ||
		cfg.Discovery.EveryS == nil || *cfg.Discovery.EveryS != 90 ||
		cfg.Discovery.Hidden == nil || !*cfg.Discovery.Hidden {
		t.Fatalf("Discovery = %+v", cfg.Discovery)
	}
	if cfg.Metrics == nil || cfg.Metrics.EveryS == nil || *cfg.Metrics.EveryS != 60 {
		t.Fatalf("Metrics = %+v", cfg.Metrics)
	}
	tc := cfg.ToolSection("claude-code")
	if tc == nil || tc.Binary != "/b" || tc.Repositories["depot"] != "/d" ||
		tc.DeadAfterMin == nil || *tc.DeadAfterMin != 45 || tc.Env["binaire"] != "kept" {
		t.Fatalf("ToolConfig = %+v", tc)
	}
	if len(tc.Models) != 1 || tc.Models[0].Label != "M" || !tc.Models[0].Default || tc.Models[0].Window != 5 {
		t.Fatalf("Models = %+v", tc.Models)
	}
	zai := cfg.AccountSection("zai")
	if zai == nil || zai.Label != "Z" || zai.Credentials != "/id" || zai.ZCodeCredentials != "/v" ||
		zai.KeyFile != "/kf" || zai.Binary != "/zb" || !reflect.DeepEqual(zai.Tools, []string{"zcode"}) {
		t.Fatalf("zai = %+v", zai)
	}
}

func TestDecodeConfigMixedKeysEnglishWins(t *testing.T) {
	raw := []byte(`{
		"outils": {"old": {}},
		"tools": {
			"claude-code": {
				"binary": "/eng",
				"binaire": "/fr",
				"repositories": {"a": "/eng-repo"},
				"depots": {"b": "/fr-repo"},
				"models": [{"id": "m1", "label": "Eng", "libelle": "Fr", "default": false, "defaut": true, "window": 100, "fenetre": 50}],
				"modeles": ["old-model"],
				"dead_after_min": 15,
				"morte_apres_min": 99
			}
		},
		"comptes": {"old": {}},
		"accounts": {
			"zai": {
				"label": "EngLabel",
				"libelle": "FrLabel",
				"tools": ["zcode"],
				"outils": ["other"],
				"credentials": "/eng-cred",
				"identifiants": "/fr-cred",
				"zcode_credentials": "/eng-z",
				"identifiants_zcode": "/fr-z",
				"key_file": "/eng-key",
				"cle_fichier": "/fr-key",
				"binary": "/eng-bin",
				"binaire": "/fr-bin"
			}
		},
		"decouverte": {"racines": ["/fr"]},
		"discovery": {"roots": ["/eng"], "racines": ["/fr-inner"], "depth": 3, "profondeur": 9, "every_s": 11, "toutes_les_s": 99, "hidden": false, "caches": true},
		"mesures": {"toutes_les_s": 99},
		"metrics": {"every_s": 12, "toutes_les_s": 88},
		"livraison": false,
		"delivery": true,
		"cle_publication": "old-pk",
		"publication_key": "eng-pk",
		"cles_publication": ["old-list"],
		"publication_keys": ["eng-list"],
		"quotas_toutes_les_s": 999,
		"quotas_every_s": 123
	}`)

	cfg, err := DecodeConfig(raw)
	if err != nil {
		t.Fatalf("DecodeConfig: %v", err)
	}
	if cfg.ToolSection("old") != nil {
		t.Fatal("French outils shadowed by English tools must not be kept")
	}
	tc := cfg.ToolSection("claude-code")
	if tc == nil || tc.Binary != "/eng" || tc.Repositories["a"] != "/eng-repo" || tc.Repositories["b"] != "" ||
		tc.DeadAfterMin == nil || *tc.DeadAfterMin != 15 {
		t.Fatalf("ToolConfig = %+v", tc)
	}
	if len(tc.Models) != 1 || tc.Models[0].ID != "m1" || tc.Models[0].Label != "Eng" ||
		tc.Models[0].Default || tc.Models[0].Window != 100 {
		t.Fatalf("Models = %+v", tc.Models)
	}
	if cfg.AccountSection("old") != nil {
		t.Fatal("French comptes shadowed by English accounts must not be kept")
	}
	zai := cfg.AccountSection("zai")
	if zai == nil || zai.Label != "EngLabel" || !reflect.DeepEqual(zai.Tools, []string{"zcode"}) ||
		zai.Credentials != "/eng-cred" || zai.ZCodeCredentials != "/eng-z" ||
		zai.KeyFile != "/eng-key" || zai.Binary != "/eng-bin" {
		t.Fatalf("zai = %+v", zai)
	}
	if cfg.Discovery == nil || !reflect.DeepEqual(cfg.Discovery.Roots, []string{"/eng"}) ||
		*cfg.Discovery.Depth != 3 || *cfg.Discovery.EveryS != 11 || *cfg.Discovery.Hidden {
		t.Fatalf("Discovery = %+v", cfg.Discovery)
	}
	if cfg.Metrics == nil || *cfg.Metrics.EveryS != 12 {
		t.Fatalf("Metrics = %+v", cfg.Metrics)
	}
	if cfg.Delivery == nil || !*cfg.Delivery {
		t.Fatalf("Delivery = %v", cfg.Delivery)
	}
	if cfg.PublicationKey != "eng-pk" || !reflect.DeepEqual(cfg.PublicationKeys, []string{"eng-list"}) ||
		*cfg.QuotasEveryS != 123 {
		t.Fatalf("top-level = (%q, %v, %v)", cfg.PublicationKey, cfg.PublicationKeys, cfg.QuotasEveryS)
	}
}

func TestDecodeConfigPolymorphicShapes(t *testing.T) {
	raw := []byte(`{
		"delivery": false,
		"discovery": false,
		"metrics": false,
		"tools": {
			"zcode": false,
			"claude-code": {"models": ["bare-a", {"id": "obj-b", "default": true}]}
		},
		"accounts": {
			"anthropic": false,
			"local_obj": {"base_url": "http://127.0.0.1:8000"},
			"local_wrap": {"endpoints": [{"base_url": "http://127.0.0.1:8001"}, {"base_url": "http://127.0.0.1:8002"}]},
			"local": [{"base_url": "http://127.0.0.1:8003"}]
		}
	}`)
	cfg, err := DecodeConfig(raw)
	if err != nil {
		t.Fatalf("DecodeConfig: %v", err)
	}
	if cfg.Delivery == nil || *cfg.Delivery {
		t.Fatalf("Delivery = %v", cfg.Delivery)
	}
	if cfg.Discovery == nil || !cfg.Discovery.Disabled {
		t.Fatalf("Discovery = %+v", cfg.Discovery)
	}
	if cfg.Metrics == nil || !cfg.Metrics.Disabled {
		t.Fatalf("Metrics = %+v", cfg.Metrics)
	}
	if tc := cfg.ToolSection("zcode"); tc == nil || !tc.Disabled {
		t.Fatalf("zcode = %+v", tc)
	}
	if ac := cfg.AccountSection("anthropic"); ac == nil || !ac.Disabled {
		t.Fatalf("anthropic = %+v", ac)
	}
	if eps := cfg.AccountSection("local_obj").LocalEndpoints(); len(eps) != 1 || eps[0].BaseURL != "http://127.0.0.1:8000" {
		t.Fatalf("local_obj = %+v", eps)
	}
	if eps := cfg.AccountSection("local_wrap").LocalEndpoints(); len(eps) != 2 || eps[1].BaseURL != "http://127.0.0.1:8002" {
		t.Fatalf("local_wrap = %+v", eps)
	}
	if eps := cfg.AccountSection("local").LocalEndpoints(); len(eps) != 1 || eps[0].BaseURL != "http://127.0.0.1:8003" {
		t.Fatalf("local = %+v", eps)
	}

	// Mutating an unrelated field re-encodes polymorphic shapes faithfully.
	cfg.Machine = "box"
	out, err := EncodeConfig(cfg)
	if err != nil {
		t.Fatalf("EncodeConfig: %v", err)
	}
	reparsed, err := DecodeConfig(out)
	if err != nil {
		t.Fatalf("re-DecodeConfig: %v", err)
	}
	if reparsed.Machine != "box" || !reparsed.Discovery.Disabled || !reparsed.Metrics.Disabled ||
		!reparsed.ToolSection("zcode").Disabled || !reparsed.AccountSection("anthropic").Disabled ||
		!reparsed.ToolSection("claude-code").Models[0].Bare {
		t.Fatalf("round-trip lost polymorphic shape: %+v", reparsed)
	}
	if len(reparsed.AccountSection("local").LocalEndpoints()) != 1 ||
		len(reparsed.AccountSection("local_wrap").LocalEndpoints()) != 2 {
		t.Fatalf("round-trip lost local endpoints")
	}
}

func TestEncodeConfigUnknownKeyPreservationAndNoOp(t *testing.T) {
	raw := []byte(`{"outils":{"claude-code":{"binaire":"/b","future_tool_opt":{"nested":true},"modeles":["bare",{"id":"m","future_model":1}]}},"decouverte":{"racines":["/r"],"future_disc":42},"mesures":{"toutes_les_s":60,"future_metric":"ok"},"comptes":{"zai":{"libelle":"Z","future_acc":9}},"future_top":"keep"}`)

	cfg, err := DecodeConfig(raw)
	if err != nil {
		t.Fatalf("DecodeConfig: %v", err)
	}

	// No-op encode returns exact original bytes (formatting, key order, French keys).
	noop, err := EncodeConfig(cfg)
	if err != nil {
		t.Fatalf("no-op EncodeConfig: %v", err)
	}
	if !bytes.Equal(noop, raw) {
		t.Fatalf("no-op rewrote config:\ngot:  %s\nwant: %s", noop, raw)
	}

	// Mutating one field emits English keys while preserving every unknown field.
	cfg.URL = "https://odea.example"
	updated, err := EncodeConfig(cfg)
	if err != nil {
		t.Fatalf("updated EncodeConfig: %v", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(updated, &doc); err != nil {
		t.Fatalf("unmarshal updated: %v", err)
	}
	if doc["future_top"] != "keep" || doc["url"] != "https://odea.example" {
		t.Fatalf("top-level unknown key lost: %v", doc)
	}
	toolsMap := doc["tools"].(map[string]any)
	claudeMap := toolsMap["claude-code"].(map[string]any)
	if claudeMap["binary"] != "/b" || claudeMap["future_tool_opt"] == nil {
		t.Fatalf("tool unknown key lost: %v", claudeMap)
	}
	modelsSlice := claudeMap["models"].([]any)
	if modelsSlice[0] != "bare" {
		t.Fatalf("bare model not preserved: %v", modelsSlice[0])
	}
	if modelsSlice[1].(map[string]any)["future_model"] != float64(1) {
		t.Fatalf("model unknown key lost: %v", modelsSlice[1])
	}
	discMap := doc["discovery"].(map[string]any)
	if discMap["future_disc"] != float64(42) {
		t.Fatalf("discovery unknown key lost: %v", discMap)
	}
	metricsMap := doc["metrics"].(map[string]any)
	if metricsMap["future_metric"] != "ok" {
		t.Fatalf("metrics unknown key lost: %v", metricsMap)
	}
	accMap := doc["accounts"].(map[string]any)["zai"].(map[string]any)
	if accMap["future_acc"] != float64(9) {
		t.Fatalf("account unknown key lost: %v", accMap)
	}
}

func TestDecodeConfigErrorsAndEmptyContainers(t *testing.T) {
	for _, bad := range []string{"", "null", "[]", `"str"`, "123", "{bad"} {
		if _, err := DecodeConfig([]byte(bad)); err == nil {
			t.Fatalf("DecodeConfig(%q) should fail", bad)
		}
	}

	raw := []byte(`{"tools":{},"accounts":{},"allowed_global_mcps":[],"discovery":{"exclusions":[]}}`)
	cfg, err := DecodeConfig(raw)
	if err != nil {
		t.Fatalf("DecodeConfig: %v", err)
	}
	cfg.Machine = "m"
	out, err := EncodeConfig(cfg)
	if err != nil {
		t.Fatalf("EncodeConfig: %v", err)
	}
	re, err := DecodeConfig(out)
	if err != nil {
		t.Fatalf("re-DecodeConfig: %v", err)
	}
	if re.Tools == nil || re.Accounts == nil || re.AllowedGlobalMCPs == nil || len(*re.AllowedGlobalMCPs) != 0 ||
		re.Discovery == nil || re.Discovery.Exclusions == nil || len(*re.Discovery.Exclusions) != 0 {
		t.Fatalf("empty containers lost on encode/decode: %+v", re)
	}
}

func TestDecodeEncodeGoogleKeyFiles(t *testing.T) {
	raw := []byte(`{
		"accounts": {
			"google": {
				"key_file": "/home/u/.odea/google-1.key",
				"label": "Google Primary",
				"key_files": [
					"/home/u/.odea/google-2.key",
					{"key_file": "/home/u/.odea/google-3.key", "label": "Google Work", "tools": ["pi"]}
				]
			}
		}
	}`)
	cfg, err := DecodeConfig(raw)
	if err != nil {
		t.Fatalf("DecodeConfig: %v", err)
	}
	googleAcc := cfg.AccountSection("google")
	if googleAcc == nil || googleAcc.KeyFile != "/home/u/.odea/google-1.key" || len(googleAcc.KeyFiles) != 2 {
		t.Fatalf("unexpected google account config: %+v", googleAcc)
	}
	if googleAcc.KeyFiles[0].KeyFile != "/home/u/.odea/google-2.key" ||
		googleAcc.KeyFiles[1].KeyFile != "/home/u/.odea/google-3.key" ||
		googleAcc.KeyFiles[1].Label != "Google Work" {
		t.Fatalf("unexpected google key_files: %+v", googleAcc.KeyFiles)
	}
	cfg.Machine = "rewritten"
	encoded, err := EncodeConfig(cfg)
	if err != nil {
		t.Fatalf("EncodeConfig: %v", err)
	}
	reread, err := DecodeConfig(encoded)
	if err != nil {
		t.Fatalf("re-DecodeConfig: %v", err)
	}
	reGoogle := reread.AccountSection("google")
	if reGoogle == nil || reGoogle.KeyFile != "/home/u/.odea/google-1.key" || len(reGoogle.KeyFiles) != 2 ||
		reGoogle.KeyFiles[0].KeyFile != "/home/u/.odea/google-2.key" ||
		reGoogle.KeyFiles[1].Label != "Google Work" {
		t.Fatalf("key_files did not round-trip: %+v", reGoogle)
	}
}
