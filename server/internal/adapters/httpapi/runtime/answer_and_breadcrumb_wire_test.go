package runtime

import (
	"encoding/json"
	"testing"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestAnswerAndBreadcrumbWireParity(t *testing.T) {
	t.Parallel()

	t.Run("permissionAnswerResponseJSON and decidePermissionResponseJSON", func(t *testing.T) {
		gotAns, err := json.Marshal(apiv3.PermissionAnswerResponse{
			RequestID: "req-1",
			State:     apiv3.PermissionRequestStateOpen,
		})
		if err != nil {
			t.Fatal(err)
		}
		wantAns := `{"request_id":"req-1","state":"open","decision":null,"reason":null,"input_sha256":null,"decided_at":null}`
		if string(gotAns) != wantAns {
			t.Fatalf("got %s, want %s", gotAns, wantAns)
		}

		gotDec, err := json.Marshal(decidePermissionResponseJSON{
			ID:        9,
			RequestID: "req-1",
			State:     domain.PermissionRequestStateAllowed,
		})
		if err != nil {
			t.Fatal(err)
		}
		wantDec := `{"id":9,"request_id":"req-1","state":"allowed","decision":null,"reason":null,"decided_at":null}`
		if string(gotDec) != wantDec {
			t.Fatalf("got %s, want %s", gotDec, wantDec)
		}
	})

	t.Run("deliveryBreadcrumbItem external author preserves handle null", func(t *testing.T) {
		ext := deliveryBreadcrumbItem(domain.DeliveryItem{MessageID: 1, AuthorExternal: true, AuthorName: "Guest"})
		bExt, err := json.Marshal(ext.Breadcrumb.From)
		if err != nil {
			t.Fatal(err)
		}
		if string(bExt) != `{"handle":null,"external":true,"name":"Guest","display_name":"Guest"}` {
			t.Fatalf("external from = %s", bExt)
		}
		internalNoHandle := deliveryBreadcrumbItem(domain.DeliveryItem{MessageID: 2, AuthorName: "Sys"})
		bInt, err := json.Marshal(internalNoHandle.Breadcrumb.From)
		if err != nil {
			t.Fatal(err)
		}
		if string(bInt) != `{"name":"Sys"}` {
			t.Fatalf("internal no-handle from = %s", bInt)
		}
	})
}
