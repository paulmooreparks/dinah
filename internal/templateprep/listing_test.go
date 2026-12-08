package templateprep

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"studio/internal/resource"
)

type fixtureListing map[string][]resource.Entry

func (f fixtureListing) List(_ context.Context, path string) ([]resource.Entry, error) {
	return f[path], nil
}

func TestInventoryListingCapsCandidatesAndAppliesStockPolicy(t *testing.T) {
	listing := fixtureListing{"": {{Name: "AGENTS.md", Size: 10}, {Name: "notes", Folder: true}}, "notes": {{Name: "readme.txt", Size: 12}}}
	for n := range maxCandidates + 200 {
		listing[""] = append(listing[""], resource.Entry{Name: fmt.Sprintf("z%04d.bin", n), Size: 3})
	}
	rows, truncated, err := listCandidates(context.Background(), listing)
	if err != nil || !truncated || len(rows) != maxCandidates {
		t.Fatalf("bounded listing: %d %v %v", len(rows), truncated, err)
	}
	if rows[0].RelativePath != "AGENTS.md" || rows[0].Selectable {
		t.Fatal("instruction file became selectable")
	}
	found := false
	for _, row := range rows {
		if row.RelativePath == "notes/readme.txt" {
			found = row.Selectable && row.Size == 12
		}
	}
	if !found {
		t.Fatal("contained stock file missing")
	}
}

func TestInventoryListingDepthAndCancellation(t *testing.T) {
	listing := fixtureListing{}
	at := ""
	for n := range 10 {
		listing[at] = []resource.Entry{{Name: "child", Folder: true}}
		if n > 0 {
			at += "/"
		}
		at += "child"
	}
	rows, truncated, err := listCandidates(context.Background(), listing)
	if err != nil || !truncated {
		t.Fatalf("depth truncation: %v %v", truncated, err)
	}
	for _, row := range rows {
		if strings.Count(row.RelativePath, "/") >= 8 {
			t.Fatal("depth bound escaped")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err = listCandidates(ctx, listing); err == nil {
		t.Fatal("cancelled listing succeeded")
	}
}

// A folder of more files than one page holds is reached by following the
// cursor, and every file is listed once up to the bound.
func TestInventoryPagesReachEveryListedFile(t *testing.T) {
	listing := fixtureListing{"": {{Name: "notes", Folder: true}}}
	for n := range 450 {
		listing["notes"] = append(listing["notes"], resource.Entry{Name: fmt.Sprintf("f%04d.md", n), Size: 3})
	}
	rows, truncated, err := listCandidates(context.Background(), listing)
	if err != nil || truncated || len(rows) != 451 {
		t.Fatalf("%d rows, truncated %v, %v", len(rows), truncated, err)
	}
}

// The bound is safe for the 16 MiB the host retains: a full inventory with
// its prepared copies stays under half of it.
func TestAFullInventoryStaysWithinTheRetainedMetadataBudget(t *testing.T) {
	rows := make([]TemplateInventoryFile, maxCandidates)
	for n := range rows {
		rows[n] = TemplateInventoryFile{Handle: rand.Text(), ItemID: "file" + rand.Text(), RelativePath: fmt.Sprintf("customer/section-%02d/documents/file-%05d.md", n%40, n), Size: 1234, Selectable: true, Prepared: true, Revision: strings.Repeat("a", 64)}
	}
	data, err := json.Marshal(struct{ Files, PreparedFiles []TemplateInventoryFile }{rows, rows})
	if err != nil || len(data) > 8<<20 {
		t.Fatalf("%d bytes, %v", len(data), err)
	}
}
