package foundation

import (
	"io"
	"sync"
)

// ImportedSourceHistory is what an imported chat's source said about its
// saved history, read from the chat's opaque source metadata
// (OfflineChat.LegacyMetadata) by the product's ImportedSourceReader.
type ImportedSourceHistory struct {
	// Complete says whether the source's saved history was complete; nil
	// means the source did not say.
	Complete *bool
	// NativeID and Provider are the provider session whose replay can
	// recover an incomplete history.
	NativeID, Provider string
	// Continued says the source chat continued an earlier one, whose rows a
	// replay of this session would not match.
	Continued bool
	// Deleted says the source had deleted the chat.
	Deleted bool
}

// ImportedSourceReader reads an importer's source format, which the store
// keeps as opaque bytes. History reads a chat's source metadata; it returns
// false when the metadata is not of its format or cannot be read. Message
// says whether a saved row, by its metadata and event ID, is the importer's
// unaltered copy of the source's message at the zero-based index. Neither
// may call back into the store.
type ImportedSourceReader struct {
	History func(metadata io.Reader) (ImportedSourceHistory, bool)
	Message func(metadata []byte, eventID string, index int64) bool
}

var importedSource struct {
	mu     sync.Mutex
	reader *ImportedSourceReader
}

// RegisterImportedSourceReader lets the product that imported chats say how
// its source format reads. There is at most one. Without one, an imported
// chat's history counts as incomplete and is never recovered by replay.
func RegisterImportedSourceReader(r ImportedSourceReader) {
	importedSource.mu.Lock()
	defer importedSource.mu.Unlock()
	if importedSource.reader != nil || r.History == nil || r.Message == nil {
		panic("foundation: imported source reader registered twice or incomplete")
	}
	importedSource.reader = &r
}

// SetImportedSourceReaderForTest replaces the reader, nil for none, and
// returns a function that restores the one before it.
func SetImportedSourceReaderForTest(r *ImportedSourceReader) func() {
	importedSource.mu.Lock()
	previous := importedSource.reader
	importedSource.reader = r
	importedSource.mu.Unlock()
	return func() {
		importedSource.mu.Lock()
		importedSource.reader = previous
		importedSource.mu.Unlock()
	}
}

func registeredImportedSourceReader() *ImportedSourceReader {
	importedSource.mu.Lock()
	defer importedSource.mu.Unlock()
	return importedSource.reader
}
