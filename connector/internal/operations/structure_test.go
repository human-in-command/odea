package operations

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"odea/connector/internal/grammar"
	"odea/connector/internal/local"
)

const shownStructure = `{"name":"Réception","purpose":"","plan":{"seats":[{"key":"desk","brief":"Trie l'été 🌞 <tôt>."}]}}`

type sentStructure struct {
	Structure    json.RawMessage `json:"structure"`
	BaseVersion  int             `json:"base_version"`
	Reason       string          `json:"reason"`
	Name         string          `json:"name"`
	Version      int             `json:"version"`
	RepositoryID int64           `json:"repository_id"`
	Mode         string          `json:"mode"`
	StructureID  int64           `json:"structure_id"`
	Seat         string          `json:"seat"`
	Confirm      bool            `json:"confirm"`
}

func structureService(t *testing.T) (*Service, *[]recordedHTTP) {
	return mockService(t, func(rec recordedHTTP, _ *http.Request) *http.Response {
		switch {
		case strings.HasPrefix(rec.Path, "/api/v3/projects"):
			return jsonResp(200, json.RawMessage(`{"id":12,"display_name":"shop"}`))
		case rec.Method == "GET" && rec.Path == "/api/v3/structures":
			return jsonResp(200, json.RawMessage(`{"structures":[{"id":5,"name":"Night desk"},{"id":6,"name":"Twin"},{"id":7,"name":"Twin"}],"text":"#5 \"Night desk\""}`))
		}
		return jsonResp(200, json.RawMessage(`{"id":5,"structure":`+shownStructure+`,"text":"the sheet"}`))
	})
}

func TestStructureCallsTheRightRoute(t *testing.T) {
	plan := `{"name":"Support"}`
	for _, tc := range []struct {
		argv []string
		text *string
		want string
		sent sentStructure
	}{
		{[]string{"structure"}, nil, "GET /api/v3/structures", sentStructure{}},
		{[]string{"structure", "5", "--version", "2"}, nil, "GET /api/v3/structures/5?version=2", sentStructure{}},
		{[]string{"structure", "Night", "desk"}, nil, "GET /api/v3/structures/5", sentStructure{}},
		{[]string{"structure", "new"}, &plan, "POST /api/v3/structures", sentStructure{}},
		{[]string{"structure", "edit", "Night desk", "--version", "3", "--reason", "Forty requests wait"}, &plan, "POST /api/v3/structures/5/versions",
			sentStructure{BaseVersion: 3, Reason: "Forty requests wait"}},
		{[]string{"structure", "validate", "5", "--version", "4", "--reason", "It held two weeks"}, nil, "POST /api/v3/structures/5/versions/4/validate",
			sentStructure{Reason: "It held two weeks"}},
		{[]string{"structure", "archive", "Night", "desk", "--reason", "Nobody follows it"}, nil, "POST /api/v3/structures/5/archive",
			sentStructure{Reason: "Nobody follows it"}},
		{[]string{"crew", "install", "#5", "--version", "3", "--name", "Shop", "--project", "shop"}, nil, "POST /api/v3/structures/5/crews",
			sentStructure{Version: 3, Name: "Shop", RepositoryID: 12}},
		{[]string{"crew", "mode", "#8", "block", "--reason", "No wrong refusal"}, nil, "POST /api/v3/crews/8/mode", sentStructure{Mode: "block", Reason: "No wrong refusal"}},
		{[]string{"crew", "replace", "8", "Night", "desk", "--reason", "Night orders"}, nil, "POST /api/v3/crews/8/replace", sentStructure{StructureID: 5, Reason: "Night orders"}},
		{[]string{"crew", "remove", "8", "--reason", "Closed"}, nil, "POST /api/v3/crews/8/remove", sentStructure{Reason: "Closed"}},
		{[]string{"crew", "ready", "8"}, nil, "POST /api/v3/crews/8/ready", sentStructure{}},
		{[]string{"crew", "ready", "#8", "--seat", "billing", "--confirm"}, nil, "POST /api/v3/crews/8/ready", sentStructure{Seat: "billing", Confirm: true}},
		{[]string{"crew", "pause", "8"}, nil, "POST /api/v3/crews/8/pause", sentStructure{}},
		{[]string{"crew", "resume", "#8"}, nil, "POST /api/v3/crews/8/resume", sentStructure{}},
	} {
		service, seen := structureService(t)
		answer := runCLI(t, service, tc.argv, tc.text)
		if len(*seen) == 0 {
			t.Errorf("%q called nothing: %v", tc.argv, answer.Get("output"))
			continue
		}
		last := (*seen)[len(*seen)-1]
		got := last.Method + " " + last.Path
		if last.Query != "" {
			got += "?" + last.Query
		}
		if got != tc.want {
			t.Errorf("%q calls %s, want %s", tc.argv, got, tc.want)
		}
		if last.Method == "GET" || len(last.RawBody) == 0 {
			continue
		}
		var sent sentStructure
		if err := json.Unmarshal(last.RawBody, &sent); err != nil {
			t.Fatalf("%q sends %s: %v", tc.argv, last.RawBody, err)
		}
		if tc.text != nil && string(sent.Structure) != plan {
			t.Errorf("%q sends the text %s", tc.argv, sent.Structure)
		}
		sent.Structure = nil
		if sent.BaseVersion != tc.sent.BaseVersion || sent.Reason != tc.sent.Reason || sent.Name != tc.sent.Name || sent.Version != tc.sent.Version || sent.RepositoryID != tc.sent.RepositoryID ||
			sent.Mode != tc.sent.Mode || sent.StructureID != tc.sent.StructureID {
			t.Errorf("%q sends %s", tc.argv, last.RawBody)
		}
	}
}

func TestStructureRefusesBeforeItCalls(t *testing.T) {
	plan, broken, list := `{"name":"Support"}`, "{\n\"name\": \"Support\",\n}", `[]`
	for name, tc := range map[string]struct {
		argv []string
		text *string
		want string
	}{
		"no text":               {[]string{"structure", "new"}, nil, "the text of the structure is expected"},
		"broken text":           {[]string{"structure", "new"}, &broken, "not one JSON object: line 3"},
		"a list":                {[]string{"structure", "new"}, &list, "not one JSON object"},
		"edit without version":  {[]string{"structure", "edit", "5", "--reason", "why"}, &plan, "--version is missing"},
		"edit without reason":   {[]string{"structure", "edit", "5", "--version", "3"}, &plan, "--reason is missing"},
		"edit of nothing":       {[]string{"structure", "edit", "--version", "3", "--reason", "why"}, &plan, "odea structure lists them"},
		"validate, no reason":   {[]string{"structure", "validate", "5", "--version", "3"}, nil, "--version and --reason"},
		"archive, no reason":    {[]string{"structure", "archive", "5"}, nil, "--reason is missing"},
		"archive a version":     {[]string{"structure", "archive", "5", "--version", "3", "--reason", "why"}, nil, "--version has no use"},
		"validate nothing":      {[]string{"structure", "validate", "--version", "3", "--reason", "why"}, nil, "odea structure lists them"},
		"crew by name":          {[]string{"crew", "remove", "Shop", "--reason", "why"}, nil, "a crew is given by its number"},
		"crew, no reason":       {[]string{"crew", "mode", "8", "block"}, nil, "--reason is missing"},
		"unknown mode":          {[]string{"crew", "mode", "8", "watch", "--reason", "why"}, nil, "the mode is observe or block"},
		"replace by nothing":    {[]string{"crew", "replace", "8", "--reason", "why"}, nil, "the new structure is missing"},
		"remove two":            {[]string{"crew", "remove", "8", "9", "--reason", "why"}, nil, "remove takes one crew"},
		"mode with a version":   {[]string{"crew", "mode", "8", "block", "--version", "2", "--reason", "why"}, nil, "--version goes with odea crew install only"},
		"ready with a reason":   {[]string{"crew", "ready", "8", "--reason", "why"}, nil, "--reason does not go with odea crew ready"},
		"ready for two":         {[]string{"crew", "ready", "8", "9"}, nil, "ready takes one crew"},
		"remove a seat":         {[]string{"crew", "remove", "8", "--seat", "billing", "--reason", "why"}, nil, "--seat and --confirm go with odea crew ready only"},
		"pause with reason":     {[]string{"crew", "pause", "8", "--reason", "why"}, nil, "--reason does not go with odea crew pause"},
		"resume with reason":    {[]string{"crew", "resume", "8", "--reason", "why"}, nil, "--reason does not go with odea crew resume"},
		"pause with value":      {[]string{"crew", "pause", "8", "extra"}, nil, "pause takes one crew"},
		"resume with value":     {[]string{"crew", "resume", "8", "extra"}, nil, "resume takes one crew"},
		"pause with version":    {[]string{"crew", "pause", "8", "--version", "2"}, nil, "--version goes with odea crew install only"},
		"resume with name":      {[]string{"crew", "resume", "8", "--name", "Shop"}, nil, "--name goes with odea crew install only"},
		"pause with project":    {[]string{"crew", "pause", "8", "--project", "shop"}, nil, "--project goes with odea crew install only"},
		"resume with seat":      {[]string{"crew", "resume", "8", "--seat", "billing"}, nil, "--seat and --confirm go with odea crew ready only"},
		"pause with confirm":    {[]string{"crew", "pause", "8", "--confirm"}, nil, "--seat and --confirm go with odea crew ready only"},
		"install without name":  {[]string{"crew", "install", "5", "--version", "3"}, nil, "--version and --name"},
		"a reason when reading": {[]string{"structure", "5", "--reason", "why"}, nil, "--reason has no use with odea structure"},
		"version zero":          {[]string{"structure", "5", "--version", "0"}, nil, "a number from 1"},
	} {
		service, seen := structureService(t)
		out, _ := runCLI(t, service, tc.argv, tc.text).Get("output").(string)
		if !strings.Contains(out, tc.want) || len(*seen) != 0 {
			t.Errorf("%s: %d calls, want %q in %q", name, len(*seen), tc.want, out)
		}
	}
	service, _ := structureService(t)
	for argument, want := range map[string]string{"Twin": "give its number instead: 6, 7", "Day desk": `no structure is called "Day desk"`} {
		if out, _ := runCLI(t, service, []string{"structure", argument}, nil).Get("output").(string); !strings.Contains(out, want) {
			t.Errorf("%s: want %q in %q", argument, want, out)
		}
	}
}

func TestStructureJSONIsReadyToBeSentBack(t *testing.T) {
	for _, ascii := range []bool{false, true} {
		var sent any
		ops := testOps(t, func(method, _ string, body any) (any, error) {
			if method == "POST" {
				sent = body
			}
			return json.RawMessage(`{"id":5,"version":3,"structure":` + shownStructure + `,"text":"the sheet"}`), nil
		})
		ops.asciiJSON = ascii
		read, err := ops.structure(A{"operation": grammar.Str("5")}, nil)
		if err != nil || read.Text != "the sheet" {
			t.Fatalf("read: %+v, %v", read, err)
		}
		shown := read.Output(true)
		if strings.Contains(shown, `\u00e9`) != ascii || strings.Contains(shown, "é") == ascii || strings.Contains(shown, "the sheet") || !strings.Contains(shown, "\n") {
			t.Errorf("ascii %v shows:\n%s", ascii, shown)
		}
		if _, err := ops.structure(A{"operation": grammar.Str("edit"), "target": grammar.Str("5"), "version": grammar.Int64(3), "reason": grammar.Str("Same")}, &shown); err != nil {
			t.Fatalf("send back: %v", err)
		}
		body, err := json.Marshal(sent)
		if err != nil {
			t.Fatal(err)
		}
		var back sentStructure
		if err := json.Unmarshal(body, &back); err != nil || !sameStructure(t, back.Structure, shownStructure) {
			t.Errorf("ascii %v sends back %s, %v", ascii, body, err)
		}
	}
}

func sameStructure(t *testing.T, got json.RawMessage, want string) bool {
	t.Helper()
	compact := func(raw []byte) string {
		var fields any
		if err := json.Unmarshal(raw, &fields); err != nil {
			t.Fatal(err)
		}
		written, err := json.Marshal(fields)
		if err != nil {
			t.Fatal(err)
		}
		return string(written)
	}
	return compact(got) == compact([]byte(want))
}

func TestStructureRefusalIsAUsage(t *testing.T) {
	ops := testOps(t, func(string, string, any) (any, error) { return nil, nil })
	_, err := ops.structure(A{"operation": grammar.Str("new"), "target": grammar.Str("Support")}, nil)
	var refusal *local.LocalRefusal
	if !errors.As(err, &refusal) || refusal.Code != "usage" || !strings.Contains(refusal.Why, "the name is in the text") {
		t.Errorf("new with a name: %v", err)
	}
}
