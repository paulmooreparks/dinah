package workspaces

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"
)

func TestTemplateEncodedPackageBoundary(t *testing.T) {
	archive := templateZip(t, []string{"template.json"}, [][]byte{templateDocument(t, nil)})
	// A prefixed ZIP keeps a small valid archive while exercising encoded size.
	for _, extra := range []int{0, 1} {
		data := make([]byte, (128<<20)+extra)
		copy(data, archive[:4])
		copy(data[len(data)-len(archive):], archive)
		pkg, err := ReadTemplate(data)
		if extra == 0 {
			if err != nil || pkg == nil {
				t.Fatalf("equality refused: %v", err)
			}
		} else if err == nil || !strings.Contains(err.Error(), "128 MiB") || pkg != nil {
			t.Fatalf("over-limit package: %v", err)
		}
	}
}

func TestTemplateContentsCountsRepeatedMaterializedFiles(t *testing.T) {
	body := make([]byte, 50<<20)
	sum := sha256.Sum256(body)
	hash := hex.EncodeToString(sum[:])
	doc := templateDocument(t, func(v map[string]any) {
		files := []any{}
		for n := range 3 {
			files = append(files, map[string]any{"id": fmt.Sprintf("file%d", n), "path": fmt.Sprintf("file%d.bin", n), "size": len(body), "sha256": hash})
		}
		v["folder"] = map[string]any{"files": files}
	})
	data := templateZip(t, []string{"template.json", "files/" + hash}, [][]byte{doc, body})
	if _, err := ReadTemplate(data); err == nil || !strings.Contains(err.Error(), "decoded") {
		t.Fatalf("repeated hash bypassed materialized bound: %v", err)
	}
}
