package state

import (
	"encoding/json"
	"testing"
)

func TestUnmarshalReadsFormerKeys(t *testing.T) {
	var l []struct {
		Key    string            `json:"key"`
		Folder string            `json:"folder"`
		Env    map[string]string `json:"env"`
		Relay  *struct {
			Start string `json:"start"`
		} `json:"acp_relay"`
		PromptID int64 `json:"prompt_id"`
	}
	former := `[{"cle":"k","dossier":"/d","env":{"cle":"kept","nom":"kept"},"relais_acp":{"debut":"s"},"prompt_id":9007199254740993}]`
	if err := Unmarshal([]byte(former), &l); err != nil {
		t.Fatal(err)
	}
	got, _ := json.Marshal(l)
	want := `[{"key":"k","folder":"/d","env":{"cle":"kept","nom":"kept"},"acp_relay":{"start":"s"},"prompt_id":9007199254740993}]`
	if string(got) != want {
		t.Errorf("%s", got)
	}
	var one struct {
		Text string `json:"text"`
	}
	if err := Unmarshal([]byte(`{"texte":"old","text":"new"}`), &one); err != nil || one.Text != "new" {
		t.Errorf("%q %v", one.Text, err)
	}
	if err := Unmarshal([]byte(`{`), &one); err == nil {
		t.Error("an unreadable file must stay an error")
	}
}

func TestUnmarshalPreservesUnknownKeysAndNestedEnv(t *testing.T) {
	input := `{"cle":"k1","custom_unknown":"keep-me","env":{"cle":"user-cle","binaire":"user-bin"},"nested":{"binaire":"/bin/tool","unknown_nested":42}}`
	var dst struct {
		Key    string            `json:"key"`
		Env    map[string]string `json:"env"`
		Nested struct {
			Binary string `json:"binary"`
		} `json:"nested"`
	}
	if err := Unmarshal([]byte(input), &dst); err != nil {
		t.Fatal(err)
	}
	if dst.Key != "k1" {
		t.Fatalf("key = %q, want k1", dst.Key)
	}
	if dst.Env["cle"] != "user-cle" || dst.Env["binaire"] != "user-bin" {
		t.Fatalf("env keys were renamed: %+v", dst.Env)
	}
	if dst.Nested.Binary != "/bin/tool" {
		t.Fatalf("nested binary = %q, want /bin/tool", dst.Nested.Binary)
	}
}
