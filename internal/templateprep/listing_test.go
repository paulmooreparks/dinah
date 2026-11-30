package templateprep

import (
	"context"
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
	for n := range 2200 {
		listing[""] = append(listing[""], resource.Entry{Name: fmt.Sprintf("z%04d.bin", n), Size: 3})
	}
	rows, truncated, err := listCandidates(context.Background(), listing)
	if err != nil || !truncated || len(rows) != 2000 {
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
