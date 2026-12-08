package templateprep

import (
	"context"
	"sort"
	"strings"

	"studio/internal/resource"
	"studio/internal/resource/localfs"
	"studio/internal/workspaces"
)

// maxCandidates bounds the files and folders one inventory lists, and the
// files one preparation may select. Each row is about 300 bytes of retained
// metadata, and the host keeps 16 MiB of it in all (inventory.go), so a full
// inventory is about 3 MiB, twice that with the prepared copies.
const maxCandidates = 10000
const maxDepth = 8

// listCandidates has only metadata-listing authority. It cannot read file bodies.
func listCandidates(ctx context.Context, folder resource.Lister) ([]TemplateInventoryFile, bool, error) {
	rows := []TemplateInventoryFile{}
	truncated := false
	var walk func(string, int) error
	walk = func(parent string, depth int) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		entries, err := folder.List(ctx, parent)
		if err != nil {
			return err
		}
		entries = append([]resource.Entry(nil), entries...)
		sort.Slice(entries, func(i, j int) bool { return entries[i].Name < entries[j].Name })
		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				return err
			}
			if localfs.HiddenName(entry.Name, false) || strings.ContainsAny(entry.Name, "/\\") {
				continue
			}
			if len(rows) == maxCandidates {
				truncated = true
				return nil
			}
			path := entry.Name
			if parent != "" {
				path = parent + "/" + entry.Name
			}
			_, policyErr := workspaces.TemplatePath(path)
			row := TemplateInventoryFile{RelativePath: strings.Clone(path), Directory: entry.Folder, Size: entry.Size, Selectable: policyErr == nil && !entry.Folder && entry.Size >= 0 && entry.Size <= resource.MaxFile}
			switch {
			case entry.Folder || row.Selectable:
			case policyErr != nil:
				row.Reason = policyErr.Error()
			case entry.Size > resource.MaxFile:
				row.Reason = "The file is larger than a stock file may be."
			default:
				row.Reason = "The size of the file is not known."
			}
			rows = append(rows, row)
			if entry.Folder && policyErr == nil {
				if depth == maxDepth {
					truncated = true
					continue
				}
				if err := walk(path, depth+1); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := walk("", 1); err != nil {
		return nil, false, err
	}
	return rows, truncated, nil
}
