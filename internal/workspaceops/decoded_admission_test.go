package workspaceops

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"testing"

	"studio/internal/workspaces"
)

func decodedBoundaryPackage(t *testing.T, repeated, inline, inflateOver bool, materializedOver int) []byte {
	t.Helper()
	a := make([]byte, 50<<20)
	b := a
	if !repeated {
		b = bytes.Repeat([]byte{1}, 50<<20)
	}
	hash := func(data []byte) string { sum := sha256.Sum256(data); return hex.EncodeToString(sum[:]) }
	inlineSize := 0
	if inline {
		inlineSize = 1
	}
	cSize := 28 << 20
	var doc, c []byte
	for range 5 {
		c = bytes.Repeat([]byte{2}, cSize)
		files := []map[string]any{{"id": "a", "path": "a.bin", "size": len(a), "sha256": hash(a)}, {"id": "b", "path": "b.bin", "size": len(b), "sha256": hash(b)}, {"id": "c", "path": "c.bin", "size": len(c), "sha256": hash(c)}}
		if inline {
			files = append(files, map[string]any{"id": "inline", "path": "inline.txt", "size": 1, "sha256": hash([]byte("z")), "text": "z"})
		}
		var err error
		doc, err = json.Marshal(map[string]any{"format": "dinah-workspace-template", "version": 1, "id": "boundary", "revision": 1, "title": "Invented boundary", "folder": map[string]any{"files": files}})
		if err != nil {
			t.Fatal(err)
		}
		want := workspaces.MaxTemplateContentsBytes - len(a) - len(b) - len(doc) - inlineSize + materializedOver
		if want == cSize {
			break
		}
		cSize = want
	}
	if len(a)+len(b)+len(c)+len(doc)+inlineSize != workspaces.MaxTemplateContentsBytes+materializedOver {
		t.Fatal("boundary fixture did not converge")
	}
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	write := func(name string, data []byte) {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	write("template.json", doc)
	seen := map[string]bool{}
	for _, body := range [][]byte{a, b, c} {
		name := "files/" + hash(body)
		if !seen[name] {
			write(name, body)
			seen[name] = true
		}
	}
	if inflateOver {
		extra := []byte("q")
		write("files/"+hash(extra), extra)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestDecodedCollectionBoundariesThroughReaderAndGoPort(t *testing.T) {
	for _, test := range []struct {
		name                          string
		repeated, inline, inflateOver bool
		materializedOver              int
		refused                       bool
	}{
		{name: "inflated equality"},
		{name: "inflated one byte over", inflateOver: true, refused: true},
		{name: "materialized equality with inline", repeated: true, inline: true},
		{name: "materialized one byte over with inline", repeated: true, inline: true, materializedOver: 1, refused: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			data := decodedBoundaryPackage(t, test.repeated, test.inline, test.inflateOver, test.materializedOver)
			pkg, err := workspaces.ReadTemplate(data)
			if test.refused {
				var limit *workspaces.TemplateLimitError
				if !errors.As(err, &limit) || limit.Code != "decoded_contents_limit" || pkg != nil {
					t.Fatalf("decoder refusal: %v", err)
				}
			} else if err != nil {
				t.Fatalf("decoder equality: %v", err)
			}
			pkg = nil
			s := NewService(t.TempDir(), Ports{Observe: func(_ context.Context, r PlanRequest, pkg *workspaces.TemplatePackage) (Environment, error) {
				files := map[string]FileObservation{}
				for _, file := range pkg.Template.Folder.Files {
					files[file.Path] = FileObservation{}
				}
				return Environment{Target: r.Target, Root: "root", RootExists: true, Files: files}, nil
			}})
			binding := NewPlanningBinding(context.Background(), s.Plan)
			defer binding.Shutdown(context.Background())
			_, err = binding.Port().PlanWorkspaceOperation(context.Background(), PlanRequest{Kind: "create", Target: "target"}, data)
			if test.refused {
				var p *Problem
				if !errors.As(err, &p) || p.Code != "decoded_contents_limit" || len(s.reviews) != 0 {
					t.Fatalf("Go refusal retained review: %v", err)
				}
			} else if err != nil || len(s.reviews) != 1 {
				t.Fatalf("Go equality: %v", err)
			}
		})
	}
}
