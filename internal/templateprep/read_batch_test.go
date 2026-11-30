package templateprep

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"reflect"
	"testing"

	"studio/internal/resource"
)

type blobFixture map[string][]byte

func (f blobFixture) ReadBlob(_ context.Context, path string) ([]byte, error) {
	b, ok := f[path]
	if !ok {
		return nil, resource.ErrNotFound
	}
	return append([]byte(nil), b...), nil
}

func TestPreparedReadBatchIsBinaryAndAllOrNothing(t *testing.T) {
	body := []byte{0, 1, 255, 2}
	sum := sha256.Sum256(body)
	row := TemplateInventoryFile{ItemID: "file1", Handle: "handle1", RelativePath: "image.bin", Size: int64(len(body)), Selectable: true, Prepared: true, Revision: hex.EncodeToString(sum[:])}
	verify := func(context.Context) error { return nil }
	files, findings, err := readBatch(context.Background(), blobFixture{"image.bin": body}, []TemplateInventoryFile{row}, verify)
	if err != nil || len(findings) != 0 || len(files) != 1 || !reflect.DeepEqual(files[0].Data, body) {
		t.Fatalf("binary batch: %v %v", findings, err)
	}
	missing := row
	missing.Handle = "handle2"
	missing.ItemID = "file2"
	missing.RelativePath = "missing.bin"
	files, findings, err = readBatch(context.Background(), blobFixture{"image.bin": body}, []TemplateInventoryFile{row, missing}, verify)
	if err != nil || len(files) != 0 || len(findings) != 1 || findings[0].Code != "file_missing" {
		t.Fatalf("partial batch escaped: %v %v", findings, err)
	}
	files, findings, err = readBatch(context.Background(), blobFixture{"image.bin": {9, 9, 9, 9}}, []TemplateInventoryFile{row}, verify)
	if err != nil || len(files) != 0 || len(findings) != 1 || findings[0].Code != "file_changed" {
		t.Fatal("changed revision accepted")
	}
}

func TestReadBatchRevalidatesMappingAfterBytes(t *testing.T) {
	calls := 0
	verify := func(context.Context) error {
		calls++
		if calls == 2 {
			return errors.New("private mapping detail")
		}
		return nil
	}
	row := TemplateInventoryFile{Handle: "handle", ItemID: "file", RelativePath: "safe.bin", Size: 1, Selectable: true}
	files, findings, err := readBatch(context.Background(), blobFixture{"safe.bin": {7}}, []TemplateInventoryFile{row}, verify)
	if err != nil || len(files) != 0 || len(findings) != 1 || findings[0].Code != "stale_inventory" || findings[0].Reason == "private mapping detail" {
		t.Fatal("retargeted root returned bytes or provider detail")
	}
}

func TestReadBatchRejectsForbiddenAndOverBudgetBeforeReads(t *testing.T) {
	for _, rows := range [][]TemplateInventoryFile{
		{{Handle: "h", ItemID: "f", RelativePath: "../outside", Selectable: true}},
		{{Handle: "h", ItemID: "f", RelativePath: "AGENTS.md", Selectable: true}},
		{{Handle: "h", ItemID: "f", RelativePath: "a.bin", Size: 40 << 20, Selectable: true}, {Handle: "i", ItemID: "g", RelativePath: "b.bin", Size: 40 << 20, Selectable: true}, {Handle: "j", ItemID: "k", RelativePath: "c.bin", Size: 40 << 20, Selectable: true}},
	} {
		files, findings, err := readBatch(context.Background(), nil, rows, func(context.Context) error { return nil })
		if err != nil || len(files) != 0 || len(findings) == 0 {
			t.Fatal("invalid batch reached byte reader")
		}
	}
}
