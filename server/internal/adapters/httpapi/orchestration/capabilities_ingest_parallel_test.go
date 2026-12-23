package orchestration

import (
	"encoding/json"
	"testing"
)

func TestWithParallelAccountsKeepsTheDeclaration(t *testing.T) {
	present := map[string]json.RawMessage{"present": json.RawMessage(`{}`)}
	yes, no := true, false

	got, err := withParallelAccounts(present, &yes)
	if err != nil {
		t.Fatal(err)
	}
	if string(got["parallel_accounts"]) != "true" {
		t.Fatalf("declared true stored as %s", got["parallel_accounts"])
	}
	if _, ok := got["present"]; !ok {
		t.Fatal("the other capabilities must be kept")
	}

	got, err = withParallelAccounts(present, &no)
	if err != nil {
		t.Fatal(err)
	}
	if string(got["parallel_accounts"]) != "false" {
		t.Fatalf("declared false stored as %s", got["parallel_accounts"])
	}

	// A connector that does not send the fact adds nothing: the server reads it as unknown.
	got, err = withParallelAccounts(present, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := got["parallel_accounts"]; ok {
		t.Fatal("an absent declaration must not invent a value")
	}
}
