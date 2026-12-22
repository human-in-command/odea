package content

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"odea/shared/apiv3"
)

// jsonFieldNames lists the JSON names of the exported fields of a struct type.
func jsonFieldNames(t *testing.T, typ reflect.Type) []string {
	t.Helper()
	names := make([]string, 0, typ.NumField())
	for i := 0; i < typ.NumField(); i++ {
		tag := strings.Split(typ.Field(i).Tag.Get("json"), ",")[0]
		if tag == "" || tag == "-" {
			t.Fatalf("%s.%s has no json name", typ.Name(), typ.Field(i).Name)
		}
		names = append(names, tag)
	}
	return names
}

// gatewayGuideSection8 returns the error section of the rendered guide.
func gatewayGuideSection8(t *testing.T) string {
	t.Helper()
	md := renderGatewayDocMarkdown("https://odea.test")
	start := strings.Index(md, "## 8. Error Codes")
	end := strings.Index(md, "## 9. Quick curl Example")
	if start < 0 || end < start {
		t.Fatal("guide error section (8) not found")
	}
	return md[start:end]
}

func TestGatewayGuideErrorExampleMatchesEnvelopeType(t *testing.T) {
	section := gatewayGuideSection8(t)

	const opening = "```json\n"
	open := strings.Index(section, opening)
	if open < 0 {
		t.Fatal("guide error section has no json example")
	}
	body := section[open+len(opening):]
	closing := strings.Index(body, "\n```")
	if closing < 0 {
		t.Fatal("guide json example is not closed")
	}
	var example map[string]json.RawMessage
	if err := json.Unmarshal([]byte(body[:closing]), &example); err != nil {
		t.Fatalf("guide json example does not parse: %v", err)
	}

	envelope := jsonFieldNames(t, reflect.TypeOf(apiv3.ErrorResponse{}))
	known := make(map[string]bool, len(envelope))
	for _, name := range envelope {
		known[name] = true
	}
	for key := range example {
		if !known[key] {
			t.Errorf("guide example shows key %q, absent from apiv3.ErrorResponse", key)
		}
	}
	for _, required := range []string{"error", "why", "what_to_do"} {
		if _, ok := example[required]; !ok {
			t.Errorf("guide example lacks required key %q", required)
		}
	}
	for _, stale := range []string{"message", "action"} {
		if _, ok := example[stale]; ok {
			t.Errorf("guide example still shows the old key %q", stale)
		}
	}
	for _, name := range envelope {
		if !strings.Contains(section, "`"+name+"`") {
			t.Errorf("guide error section does not document ErrorResponse field %q", name)
		}
	}
	for _, name := range jsonFieldNames(t, reflect.TypeOf(apiv3.FieldProblem{})) {
		if !strings.Contains(section, name) {
			t.Errorf("guide error section does not document FieldProblem field %q", name)
		}
	}
}

func TestGatewayGuideDocumentsRefusalCodesAndReplyTo(t *testing.T) {
	section := gatewayGuideSection8(t)
	for _, code := range []string{string(apiv3.CodeRecipientRequired), "stale_after"} {
		if !strings.Contains(section, "`"+code+"`") {
			t.Errorf("guide error table does not list the refusal %q", code)
		}
	}

	md := renderGatewayDocMarkdown("https://odea.test")
	start := strings.Index(md, "## 5. Post a Message")
	end := strings.Index(md, "## 5b.")
	if start < 0 || end < start {
		t.Fatal("guide post-message section (5) not found")
	}
	if !strings.Contains(md[start:end], "reply_to") {
		t.Error("guide post-message section does not document reply_to")
	}
}
