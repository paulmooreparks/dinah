package templateprep

import (
	"context"
	"sort"
	"strings"

	"studio/internal/resource"
	"studio/internal/resource/localfs"
	"studio/internal/workspaces"
)

const maxCandidates = 2000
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
			rows = append(rows, TemplateInventoryFile{RelativePath: strings.Clone(path), Directory: entry.Folder, Size: entry.Size, Selectable: policyErr == nil && !entry.Folder && entry.Size >= 0 && entry.Size <= resource.MaxFile})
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
