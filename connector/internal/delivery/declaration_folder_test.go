package delivery

import (
	"encoding/json"
	"strings"
	"testing"

	"odea/connector/internal/contract"
)

func TestDeclarationBodyCarriesTheFolderProof(t *testing.T) {
	sig := contract.Signal{
		Tool: "claude-code", Key: "k", Cwd: "/srv/app", RepoRoot: "/srv/app",
		FolderProof: "64769:131", PathCaseInsensitive: true,
	}
	body := DeclarationBody(sig, "app", contract.System{}, nil)
	if body.FolderProof != "64769:131" || !body.PathCaseInsensitive {
		t.Fatalf("body = %+v, want the proof and the case probe", body)
	}
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"folder_proof":"64769:131"`) || !strings.Contains(string(raw), `"path_case_insensitive":true`) {
		t.Fatalf("json = %s", raw)
	}
}

func TestDeclarationBodyOmitsAbsentProof(t *testing.T) {
	body := DeclarationBody(contract.Signal{Tool: "claude-code", Key: "k", Cwd: "/tmp/wt"}, "app", contract.System{}, nil)
	raw, _ := json.Marshal(body)
	if strings.Contains(string(raw), "folder_proof") || strings.Contains(string(raw), "path_case_insensitive") {
		t.Fatalf("a worktree or an unreadable folder sends no proof, json = %s", raw)
	}
}
