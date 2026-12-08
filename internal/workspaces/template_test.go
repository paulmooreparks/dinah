package workspaces

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"
)

func templateDocument(t *testing.T, change func(map[string]any)) []byte {
	t.Helper()
	v := map[string]any{"format": "dinah-workspace-template", "version": 1, "id": "example", "revision": 1, "title": "Example"}
	if change != nil {
		change(v)
	}
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func templateZip(t *testing.T, names []string, bodies [][]byte) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for i, name := range names {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = w.Write(bodies[i]); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestTemplateBareAndArchiveHaveSameIdentity(t *testing.T) {
	body := []byte("Example stock file\n")
	sum := sha256.Sum256(body)
	hash := hex.EncodeToString(sum[:])
	doc := templateDocument(t, func(v map[string]any) {
		v["future"] = map[string]any{"revision": 7}
		v["folder"] = map[string]any{"files": []any{map[string]any{"id": "readme", "path": "notes/readme.txt", "sha256": hash, "size": len(body), "text": string(body), "futureFile": true}}}
	})
	bare, err := ReadTemplate(doc)
	if err != nil {
		t.Fatal(err)
	}
	archived, err := ReadTemplate(templateZip(t, []string{"template.json"}, [][]byte{doc}))
	if err != nil {
		t.Fatal(err)
	}
	if bare.Digest != archived.Digest || bare.Digest == "" {
		t.Fatal("container changed template identity")
	}
	got, err := bare.File("readme")
	if err != nil || !bytes.Equal(got, body) {
		t.Fatalf("stock bytes: %q, %v", got, err)
	}
	round, err := json.Marshal(bare.Template)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(round, []byte(`"future"`)) || !bytes.Contains(round, []byte(`"futureFile"`)) {
		t.Fatalf("unknown fields lost: %s", round)
	}
}

func TestTemplateRejectsUnsafeAndPrivatePackages(t *testing.T) {
	doc := templateDocument(t, nil)
	for name, data := range map[string][]byte{
		"history":         templateZip(t, []string{"template.json", "chats/history.json"}, [][]byte{doc, []byte(`{}`)}),
		"traversal":       templateZip(t, []string{"template.json", "../outside"}, [][]byte{doc, nil}),
		"duplicate":       templateZip(t, []string{"template.json", "TEMPLATE.JSON"}, [][]byte{doc, doc}),
		"unknown-version": templateDocument(t, func(v map[string]any) { v["version"] = 2 }),
		"messages":        templateDocument(t, func(v map[string]any) { v["messages"] = []any{} }),
		"local-source": templateDocument(t, func(v map[string]any) {
			v["sources"] = []any{map[string]any{"id": "s", "kind": "local-folder", "name": "Local", "locator": map[string]any{"path": "C:/local"}}}
		}),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ReadTemplate(data); err == nil {
				t.Fatal("unsafe package accepted")
			}
		})
	}
}

func TestTemplateChecksStockHashAndPathsBeforeApply(t *testing.T) {
	body := []byte("stock")
	sum := sha256.Sum256(body)
	hash := hex.EncodeToString(sum[:])
	for _, path := range []string{"../out", "/absolute", "C:/absolute", ".hidden/x", "AGENTS.md", "safe/AGENTS.md", "safe/AGENTS.md.", "safe/AGENTS~1.MD", "safe/CON.txt", "safe/COM¹.txt", "safe/file?.txt"} {
		doc := templateDocument(t, func(v map[string]any) {
			v["folder"] = map[string]any{"files": []any{map[string]any{"id": "f", "path": path, "sha256": hash, "size": len(body)}}}
		})
		if _, err := ReadTemplate(templateZip(t, []string{"template.json", "files/" + hash}, [][]byte{doc, body})); err == nil {
			t.Errorf("path accepted: %s", path)
		}
	}
	doc := templateDocument(t, func(v map[string]any) {
		v["folder"] = map[string]any{"files": []any{map[string]any{"id": "f", "path": "stock.txt", "sha256": hash, "size": len(body)}}}
	})
	if _, err := ReadTemplate(templateZip(t, []string{"template.json", "files/" + hash}, [][]byte{doc, []byte("other")})); err == nil {
		t.Fatal("damaged stock bytes accepted")
	}
	if _, err := ReadTemplate(templateZip(t, []string{"template.json", "files/" + hash}, [][]byte{doc, body})); err != nil {
		t.Fatal(err)
	}
}

func TestTemplateRefusesAmbiguousJSONAndRoleCycles(t *testing.T) {
	if _, err := ReadTemplate([]byte(`{"format":"dinah-workspace-template","version":1,"id":"one","ID":"two","revision":1,"title":"Example"}`)); err == nil {
		t.Fatal("duplicate JSON key accepted")
	}
	doc := templateDocument(t, func(v map[string]any) {
		v["team"] = map[string]any{
			"lead":    map[string]any{"id": "lead", "title": "Lead", "remit": "Guide", "provider": "example"},
			"members": []any{map[string]any{"id": "a", "title": "A", "remit": "Work", "provider": "example", "lead": "b"}, map[string]any{"id": "b", "title": "B", "remit": "Work", "provider": "example", "lead": "a"}},
		}
	})
	if _, err := ReadTemplate(doc); err == nil {
		t.Fatal("role cycle accepted")
	}
}

func TestTemplatePathRefusesNamesWithCharactersThatCannotBeShown(t *testing.T) {
	for _, bad := range []string{"CUserspaulAppDataLocalTempgap02_att.json", "notes/a\u0007b.md", "notes/͸.md", "bad\xffname.md"} {
		if _, err := TemplatePath(bad); err == nil || err.Error() != "The name has characters that cannot be shown." {
			t.Fatalf("%q: %v", bad, err)
		}
	}
	for _, good := range []string{"notes/readme.md", "Übersicht/Kündigung.md", "メモ/概要.md", "a b/c d.md"} {
		if _, err := TemplatePath(good); err != nil {
			t.Fatalf("%q: %v", good, err)
		}
	}
}
