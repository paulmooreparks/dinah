package foundation

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
)

// OfflineMetadataRange contains exact opaque bytes, without UTF-8 conversion.
type OfflineMetadataRange struct {
	Bytes []byte
	Next  int64
	Done  bool
}

// ReadImportedChatSourceMetadata provides bounded access to either the chat or
// recycle source metadata. The caller selects the original imported chat ID.
// For a small value, ImportedChatSource also returns the complete bytes.
func (s *Store) ReadImportedChatSourceMetadata(ctx context.Context, id, kind string, offset int64) (out OfflineMetadataRange, err error) {
	if kind != "chat" && kind != "recycle" || offset < 0 {
		return out, ErrInvalid
	}
	source, imported, err := s.ImportedChatSource(ctx, id)
	if err != nil {
		return out, err
	}
	if !imported {
		return out, sql.ErrNoRows
	}
	data, total := source.LegacyMetadata, source.LegacyMetadataBytes
	if kind == "recycle" {
		data, total = source.RecycleMetadata, source.RecycleMetadataBytes
	}
	if offset > total {
		return out, ErrInvalid
	}
	if offset == total {
		return OfflineMetadataRange{Bytes: []byte{}, Next: offset, Done: true}, nil
	}
	var start int64
	if len(data) == 0 {
		err = s.db.QueryRowContext(ctx, `SELECT start_byte,bytes FROM imported_chat_source_chunks WHERE chat_id=? AND kind=? AND start_byte<=? ORDER BY start_byte DESC LIMIT 1`, id, kind, offset).Scan(&start, &data)
		if err != nil {
			return out, err
		}
	}
	if offset < start || offset-start >= int64(len(data)) {
		return out, ErrInvalid
	}
	end := min(total, start+int64(len(data)), offset+ChunkBytes)
	return OfflineMetadataRange{Bytes: data[offset-start : end-start], Next: end, Done: end == total}, nil
}

func consumeImportMetadata(ctx context.Context, tx *sql.Tx, encoder *json.Encoder, chat, kind string, open OfflineMetadataReader, retry bool) (err error) {
	if err = encoder.Encode([]any{kind, open != nil}); err != nil || open == nil {
		return err
	}
	input, err := open(ctx)
	if err != nil {
		if input != nil {
			err = errors.Join(err, input.Close())
		}
		return err
	}
	if input == nil {
		return ErrInvalid
	}
	defer func() { err = errors.Join(err, input.Close()) }()
	if !retry {
		if _, err = tx.ExecContext(ctx, `INSERT INTO imported_chat_source_streams VALUES(?,?,0)`, chat, kind); err != nil {
			return err
		}
	}
	h := sha256.New()
	buffer := make([]byte, ChunkBytes)
	offset := int64(0)
	reader := &contextReader{ctx, input}
	filled, emptyReads := 0, 0
	for {
		// ReadFull can replace a short EOF or discard a non-EOF error when
		// the buffer fills. The source's original error is authoritative.
		n, readErr := reader.Read(buffer[filled:])
		if n < 0 || n > len(buffer)-filled {
			return ErrInvalid
		}
		if readErr != nil && readErr != io.EOF {
			return readErr
		}
		filled += n
		if n == 0 && readErr == nil {
			emptyReads++
			if emptyReads >= 100 {
				return io.ErrNoProgress
			}
		} else {
			emptyReads = 0
		}
		if filled == len(buffer) || readErr == io.EOF {
			if filled > 0 {
				_, _ = h.Write(buffer[:filled])
				if !retry {
					if _, err = tx.ExecContext(ctx, `INSERT INTO imported_chat_source_chunks VALUES(?,?,?,?)`, chat, kind, offset, buffer[:filled]); err != nil {
						return err
					}
				}
				offset += int64(filled)
			}
			filled = 0
		}
		if readErr == io.EOF {
			break
		}
	}
	if !retry {
		if _, err = tx.ExecContext(ctx, `UPDATE imported_chat_source_streams SET total_bytes=? WHERE chat_id=? AND kind=?`, offset, chat, kind); err != nil {
			return err
		}
	}
	return encoder.Encode([]any{offset, hex.EncodeToString(h.Sum(nil))})
}
