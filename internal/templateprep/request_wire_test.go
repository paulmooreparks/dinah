package templateprep

import (
	"encoding/json"
	"testing"
)

func TestInventorySelectionWirePreservesExplicitEmptySources(t *testing.T) {
	for _, input := range []string{`{"workspaceId":"w"}`, `{"workspaceId":"w","sourceHandles":null}`, `{"workspaceId":"w","sourceHandles":[]}`, `{"workspaceId":"w","sourceHandles":["s"]}`, `{"workspaceId":"w","leadHandle":"lead"}`, `{"workspaceId":"w","folderCursor":"cursor","prepareFiles":["file"]}`} {
		var request TemplateInventoryRequest
		if err := json.Unmarshal([]byte(input), &request); err != nil {
			t.Fatal(err)
		}
		encoded, err := json.Marshal(request)
		if err != nil {
			t.Fatal(err)
		}
		var decoded TemplateInventoryRequest
		if err = json.Unmarshal(encoded, &decoded); err != nil {
			t.Fatal(err)
		}
		if (request.SourceHandles == nil) != (decoded.SourceHandles == nil) {
			t.Fatalf("selection intent lost: %s becomes %s", input, encoded)
		}
		if len(request.SourceHandles) != len(decoded.SourceHandles) || request.LeadHandle != decoded.LeadHandle || request.FolderCursor != decoded.FolderCursor || len(request.PrepareFiles) != len(decoded.PrepareFiles) {
			t.Fatalf("request changed: %s", encoded)
		}
	}
}
