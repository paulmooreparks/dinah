package templateprep

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"

	"studio/internal/resource"
	"studio/internal/workspaces"
)

const maxBatchFiles = 200
const maxBatchBytes = 100 << 20

// readBatch returns no partial bytes. Its caller owns reservations and commits
// consumption only after this function and its final freshness check succeed.
func readBatch(ctx context.Context, reader resource.BlobReader, rows []TemplateInventoryFile, verify func(context.Context) error) ([]WorkspaceTemplateBytes, []TemplateInventoryFinding, error) {
	empty := []WorkspaceTemplateBytes{}
	fail := func(row TemplateInventoryFile, code, reason string) ([]WorkspaceTemplateBytes, []TemplateInventoryFinding, error) {
		return empty, []TemplateInventoryFinding{{ItemID: row.ItemID, Code: code, Reason: reason}}, nil
	}
	if err := ctx.Err(); err != nil {
		return empty, nil, err
	}
	if len(rows) == 0 || len(rows) > maxBatchFiles {
		return fail(TemplateInventoryFile{}, "limit_exceeded", "Choose between one and 200 prepared files for a batch.")
	}
	seen := map[string]bool{}
	var expected int64
	for _, row := range rows {
		if seen[row.Handle] || row.Handle == "" {
			return fail(row, "path_refused", "The file selection contains an invalid or repeated handle.")
		}
		seen[row.Handle] = true
		if _, err := workspaces.TemplatePath(row.RelativePath); err != nil || row.Directory || !row.Selectable {
			return fail(row, "path_refused", "The selected path is unavailable for stock files.")
		}
		if row.Size < 0 || row.Size > resource.MaxFile || row.Size > maxBatchBytes-expected {
			return fail(row, "limit_exceeded", "Selected files exceed the per-file or 100 MiB batch limit.")
		}
		expected += row.Size
	}
	if err := verify(ctx); err != nil {
		if ctx.Err() != nil {
			return empty, nil, ctx.Err()
		}
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return empty, nil, err
		}
		return fail(TemplateInventoryFile{}, "stale_inventory", "The workspace or inventory changed. Refresh the inventory and confirm again.")
	}
	files := make([]WorkspaceTemplateBytes, 0, len(rows))
	var actual int64
	for _, row := range rows {
		if err := ctx.Err(); err != nil {
			return empty, nil, err
		}
		data, err := reader.ReadBlob(ctx, row.RelativePath)
		if err != nil {
			if ctx.Err() != nil {
				return empty, nil, ctx.Err()
			}
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return empty, nil, err
			}
			if errors.Is(err, resource.ErrNotFound) {
				return fail(row, "file_missing", "The selected file is no longer available.")
			}
			return fail(row, "file_unavailable", "The selected file could not be read.")
		}
		if err := ctx.Err(); err != nil {
			return empty, nil, err
		}
		size := int64(len(data))
		if size > resource.MaxFile || size > maxBatchBytes-actual {
			return fail(row, "limit_exceeded", "Selected file bytes exceed the per-file or 100 MiB batch limit.")
		}
		actual += size
		sum := sha256.Sum256(data)
		revision := hex.EncodeToString(sum[:])
		if row.Prepared && row.Revision != revision {
			return fail(row, "file_changed", "The selected file changed. Refresh its inventory and confirm again.")
		}
		files = append(files, WorkspaceTemplateBytes{ItemID: row.ItemID, RelativePath: row.RelativePath, Size: size, SHA256: revision, Data: data})
	}
	if err := verify(ctx); err != nil {
		if ctx.Err() != nil {
			return empty, nil, ctx.Err()
		}
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return empty, nil, err
		}
		return fail(TemplateInventoryFile{}, "stale_inventory", "The workspace or inventory changed. Refresh the inventory and confirm again.")
	}
	return files, []TemplateInventoryFinding{}, nil
}
