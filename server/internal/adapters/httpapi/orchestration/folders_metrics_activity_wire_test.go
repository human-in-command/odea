package orchestration

import (
	"encoding/json"
	"testing"

	"odea/shared/apiv3"
)

// TestFoldersWireBytes freezes the exact JSON wire bytes of
// GET /api/v3/connector/folders after moving its response struct to shared/apiv3.
func TestFoldersWireBytes(t *testing.T) {
	t.Parallel()

	t.Run("connector_folders", func(t *testing.T) {
		cases := []struct {
			name string
			in   apiv3.ConnectorFoldersResponse
			want string
		}{
			{
				name: "populated",
				in:   apiv3.ConnectorFoldersResponse{Machine: "sentinel", Folders: []string{"/repo/a", "/repo/b"}},
				want: `{"machine":"sentinel","folders":["/repo/a","/repo/b"]}`,
			},
			{
				name: "empty_slice",
				in:   apiv3.ConnectorFoldersResponse{Machine: "sentinel", Folders: []string{}},
				want: `{"machine":"sentinel","folders":[]}`,
			},
			{
				name: "nil_slice",
				in:   apiv3.ConnectorFoldersResponse{Machine: "sentinel"},
				want: `{"machine":"sentinel","folders":null}`,
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				got, err := json.Marshal(tc.in)
				if err != nil {
					t.Fatal(err)
				}
				if string(got) != tc.want {
					t.Fatalf("got %s, want %s", got, tc.want)
				}
			})
		}
	})
}
