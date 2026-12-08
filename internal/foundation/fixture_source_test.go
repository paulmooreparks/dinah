package foundation

import (
	"encoding/json"
	"io"
	"strings"
	"testing"
)

// useFixtureSourceReader registers the reader of the invented importer's
// format for the test, as internal/foundation/importfixture does for tests
// outside this package, which this package's own tests cannot import.
func useFixtureSourceReader(t testing.TB) {
	r := ImportedSourceReader{
		History: func(metadata io.Reader) (ImportedSourceHistory, bool) {
			var v struct {
				Complete                             *bool
				SessionID, Provider, ParentSessionID string
				Deleted                              bool
			}
			dec := json.NewDecoder(metadata)
			if dec.Decode(&v) != nil {
				return ImportedSourceHistory{}, false
			}
			var trailing any
			if dec.Decode(&trailing) != io.EOF {
				return ImportedSourceHistory{}, false
			}
			return ImportedSourceHistory{Complete: v.Complete, NativeID: v.SessionID, Provider: v.Provider, Continued: v.ParentSessionID != "", Deleted: v.Deleted}, true
		},
		Message: func(metadata []byte, eventID string, index int64) bool {
			var v struct {
				Legacy struct {
					Index          *int64
					TurnID, ItemID string
				}
			}
			return json.Unmarshal(metadata, &v) == nil && v.Legacy.Index != nil && *v.Legacy.Index == index && v.Legacy.TurnID == "" && v.Legacy.ItemID == "" && strings.HasPrefix(eventID, "legacy-")
		},
	}
	t.Cleanup(SetImportedSourceReaderForTest(&r))
}
