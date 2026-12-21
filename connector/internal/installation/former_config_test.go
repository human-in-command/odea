package installation

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"odea/connector/internal/config"
	"odea/connector/internal/update"
)

const formerConfig = `{"url": "https://a", "outils": {"claude-code": {"binaire": "/b", "depots": {"depot": "/d"},
 "modeles": [{"id": "m", "libelle": "M", "defaut": true, "fenetre": 5}], "env": {"binaire": "kept"}}},
 "comptes": {"zai": {"libelle": "Z", "identifiants_zcode": "/v", "outils": ["zcode"]}},
 "decouverte": {"racines": ["/r"], "profondeur": 2}, "mesures": {"toutes_les_s": 60}, "livraison": false,
 "cle_publication": "k", "quotas_toutes_les_s": 900}`

const englishConfig = `{"url": "https://a", "tools": {"claude-code": {"binary": "/b", "repositories": {"depot": "/d"}, "models": [{"id": "m", "label": "M", "default": true, "window": 5}], "env": {"binaire": "kept"}}}, "accounts": {"zai": {"label": "Z", "zcode_credentials": "/v", "tools": ["zcode"]}}, "discovery": {"roots": ["/r"], "depth": 2}, "metrics": {"every_s": 60}, "delivery": false, "publication_key": "k", "quotas_every_s": 900}`

func TestConfigFileForms(t *testing.T) {
	fromFormer, err := config.DecodeConfig([]byte(formerConfig))
	if err != nil {
		t.Fatal(err)
	}
	fromEnglish, err := config.DecodeConfig([]byte(englishConfig))
	if err != nil {
		t.Fatal(err)
	}
	if fromFormer.URL != fromEnglish.URL ||
		fromFormer.PublicationKey != fromEnglish.PublicationKey ||
		!reflect.DeepEqual(fromFormer.QuotasEveryS, fromEnglish.QuotasEveryS) ||
		!reflect.DeepEqual(fromFormer.Delivery, fromEnglish.Delivery) ||
		!reflect.DeepEqual(fromFormer.Discovery, fromEnglish.Discovery) ||
		!reflect.DeepEqual(fromFormer.Metrics, fromEnglish.Metrics) ||
		!reflect.DeepEqual(fromFormer.Tools, fromEnglish.Tools) ||
		!reflect.DeepEqual(fromFormer.Accounts, fromEnglish.Accounts) {
		t.Errorf("former and English configs decoded differently:\nformer:  %+v\nenglish: %+v", fromFormer, fromEnglish)
	}
	// Mutate URL to trigger canonical English encode, then verify English form.
	fromFormer.URL = "https://b"
	encoded, err := config.EncodeConfig(fromFormer)
	if err != nil {
		t.Fatal(err)
	}
	re, err := config.DecodeConfig(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if re.ToolSection("claude-code").Env["binaire"] != "kept" {
		t.Errorf("env key must not be translated: %+v", re.ToolSection("claude-code").Env)
	}
	both, err := config.DecodeConfig([]byte(`{"outils": {"old": {}}, "tools": {"new": {}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if both.ToolSection("old") != nil || both.ToolSection("new") == nil {
		t.Errorf("both: %+v", both.Tools)
	}
}

// Reading a former config.json, and pinning a key it already holds, leave the
// file byte for byte: a previous binary finds it as it was.
func TestFormerConfigNotRewritten(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	key := "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="
	raw := `{"outils":{},"cle_publication":"` + key + `"}`
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	conf, err := readConf(path)
	if err != nil || conf.Tools == nil {
		t.Fatalf("%v %v", conf, err)
	}
	if _, ok := update.KeysFromConfig(path)[""]; ok {
		t.Error("empty key")
	}
	if pinned, err := update.PinPublicationKey(path, key); pinned || err != nil {
		t.Fatalf("%v %v", pinned, err)
	}
	if b, _ := os.ReadFile(path); string(b) != raw {
		t.Errorf("rewritten: %s", b)
	}
}
