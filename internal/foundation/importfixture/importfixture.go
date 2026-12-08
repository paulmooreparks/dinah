// Package importfixture is the source format of the invented importer that
// the store's tests import chats with, and its foundation.ImportedSourceReader.
// Only tests use it.
//
// A chat's source metadata is a JSON object with "complete", "sessionId",
// "provider", "parentSessionId" and "deleted". A message the importer copied
// unaltered has the metadata {"legacy":{"index":n}}, with no turn or item
// ID, and an event ID that begins "legacy-".
package importfixture

import (
	"encoding/json"
	"io"
	"strings"
	"testing"

	"studio/internal/foundation"
)

// Reader reads the invented importer's format.
var Reader = foundation.ImportedSourceReader{
	History: func(metadata io.Reader) (foundation.ImportedSourceHistory, bool) {
		var v struct {
			Complete                             *bool
			SessionID, Provider, ParentSessionID string
			Deleted                              bool
		}
		dec := json.NewDecoder(metadata)
		if dec.Decode(&v) != nil {
			return foundation.ImportedSourceHistory{}, false
		}
		var trailing any
		if dec.Decode(&trailing) != io.EOF {
			return foundation.ImportedSourceHistory{}, false
		}
		return foundation.ImportedSourceHistory{Complete: v.Complete, NativeID: v.SessionID, Provider: v.Provider, Continued: v.ParentSessionID != "", Deleted: v.Deleted}, true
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

// Use registers Reader for the test and removes it when the test ends.
func Use(t testing.TB) {
	r := Reader
	t.Cleanup(foundation.SetImportedSourceReaderForTest(&r))
}
