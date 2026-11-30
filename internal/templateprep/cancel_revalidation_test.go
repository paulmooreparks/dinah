package templateprep

import (
	"context"
	"errors"
	"fmt"
	"studio/internal/resource"
	"testing"
)

func TestReviewRevalidationCancellationPreservesAuthority(t *testing.T) {
	for _, at := range []int{2, 3} {
		for _, cancelErr := range []error{context.Canceled, context.DeadlineExceeded} {
			t.Run(fmt.Sprintf("observation-%d-%v", at, cancelErr), func(t *testing.T) {
				s, view := preparedFixture(t)
				port, session, request := openReadSession(t, s, view)
				observe := s.observe
				calls := 0
				s.observe = func(ctx context.Context, id string) (Observation, error) {
					calls++
					if calls == at {
						return Observation{}, cancelErr
					}
					return observe(ctx, id)
				}
				got, err := port.ReadWorkspaceTemplateFiles(context.Background(), session.Session, request)
				if len(got.Files) != 0 || !errors.Is(err, cancelErr) {
					t.Fatalf("revalidation cancellation changed classification: files=%d findings=%+v err=%v", len(got.Files), got.Findings, err)
				}
				s.observe = observe
				got, err = port.ReadWorkspaceTemplateFiles(context.Background(), session.Session, request)
				if err != nil || len(got.Files) != 1 {
					t.Fatalf("revalidation cancellation revoked authority: %v", err)
				}
			})
		}
	}
}

type cancellationBlobReader struct{ err error }

func (r cancellationBlobReader) ReadBlob(context.Context, string) ([]byte, error) { return nil, r.err }

func TestReadBatchPreservesWrappedCancellation(t *testing.T) {
	for _, cause := range []error{context.Canceled, context.DeadlineExceeded} {
		for _, stage := range []string{"before", "blob", "after"} {
			t.Run(stage+cause.Error(), func(t *testing.T) {
				wrapped := fmt.Errorf("fixture: %w", cause)
				calls := 0
				verify := func(context.Context) error {
					calls++
					if stage == "before" && calls == 1 || stage == "after" && calls == 2 {
						return wrapped
					}
					return nil
				}
				var reader resource.BlobReader = blobFixture{"safe.bin": {7}}
				if stage == "blob" {
					reader = cancellationBlobReader{wrapped}
				}
				row := TemplateInventoryFile{Handle: "h", ItemID: "f", RelativePath: "safe.bin", Size: 1, Selectable: true}
				files, findings, err := readBatch(context.Background(), reader, []TemplateInventoryFile{row}, verify)
				if !errors.Is(err, cause) || len(files) != 0 || len(findings) != 0 {
					t.Fatalf("cancellation classified: %v %v", findings, err)
				}
			})
		}
	}
}
