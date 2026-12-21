package config

import (
	"bytes"
	"testing"
)

// rewrite decodes content, changes a setting and returns the written bytes.
func rewrite(t *testing.T, content string) []byte {
	t.Helper()
	conf, err := DecodeConfig([]byte(content))
	if err != nil {
		t.Fatal(err)
	}
	conf.Machine = "rewritten"
	written, err := EncodeConfig(conf)
	if err != nil {
		t.Fatal(err)
	}
	return written
}

func TestRewriteKeepsDiscoveryKeysAnOlderBinaryReads(t *testing.T) {
	written := rewrite(t, `{"decouverte": {"toutes_les_s": 30, "caches": true}}`)
	for _, key := range []string{`"toutes_les_s": 30`, `"caches": true`} {
		if !bytes.Contains(written, []byte(key)) {
			t.Errorf("%s missing from %s", key, written)
		}
	}
}

func TestRewriteKeepsTheKeyFileName(t *testing.T) {
	for _, name := range []string{"cle_fichier", "key_file"} {
		written := rewrite(t, `{"comptes": {"openrouter": {"`+name+`": "/k"}}}`)
		if !bytes.Contains(written, []byte(`"`+name+`": "/k"`)) {
			t.Errorf("%s missing from %s", name, written)
		}
	}
}

func TestBareTrueAccountReadsAsAbsent(t *testing.T) {
	const content = `{"accounts": {"zai": true, "kilo": {}}}`
	conf, err := DecodeConfig([]byte(content))
	if err != nil {
		t.Fatal(err)
	}
	if conf.AccountSection("zai") != nil || conf.AccountSection("kilo") == nil {
		t.Fatalf("%+v", conf.Accounts)
	}
	if written := rewrite(t, content); !bytes.Contains(written, []byte(`"zai": true`)) {
		t.Errorf("the value must survive a rewrite: %s", written)
	}
}
