//go:build foundationfixtures

package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"

	"studio/internal/foundation"
)

// verifyResult is what a verification run reports. It records counts and the
// first disagreement only, never message text, so it is safe to publish.
type verifyResult struct {
	Version      int    `json:"version"`
	Profile      string `json:"profile"`
	Messages     int    `json:"messagesChecked"`
	Pictures     int    `json:"picturesChecked"`
	PictureFiles int    `json:"pictureFilesHashed"`
	Disagreement string `json:"disagreement,omitempty"`
	Passed       bool   `json:"passed"`
}

// verify checks a profile against the invented-data oracle by reading the
// database read-only and hashing the picture files itself. It does not use
// the product's store reader, so a fault in that reader cannot hide a fault
// in the data. The expected counts come from the report that the generator
// wrote when it built the profile.
func verify(ctx context.Context, profile, expectPath string) (result verifyResult, err error) {
	result = verifyResult{Version: 1, Profile: profile}
	raw, err := os.ReadFile(expectPath)
	if err != nil {
		return result, err
	}
	var expect report
	if err = json.Unmarshal(raw, &expect); err != nil {
		return result, err
	}
	dsn := "file:" + filepath.ToSlash(filepath.Join(profile, "foundation.db")) + "?mode=ro&_pragma=busy_timeout(10000)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return result, err
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	fail := func(format string, args ...any) (verifyResult, error) {
		result.Disagreement = fmt.Sprintf(format, args...)
		return result, nil
	}

	// Ordered messages: every message is complete and its text is exactly the oracle's.
	rows, err := db.QueryContext(ctx, `SELECT m.seq, m.complete, t.bytes FROM messages m LEFT JOIN message_text t ON t.chat_id=m.chat_id AND t.seq=m.seq AND t.kind='text' WHERE m.chat_id=? ORDER BY m.seq, t.chunk_no`, expect.Messages.ChatID)
	if err != nil {
		return result, err
	}
	var (
		current int64 = -1
		text    []byte
		ordinal int
	)
	flush := func() (string, bool) {
		if current < 0 {
			return "", true
		}
		ordinal++
		if want := foundation.FixtureMessageText(ordinal); string(text) != want {
			return fmt.Sprintf("message ordinal %d (seq %d) text differs from the oracle", ordinal, current), false
		}
		result.Messages++
		return "", true
	}
	for rows.Next() {
		var seq int64
		var complete bool
		var chunk []byte
		if err = rows.Scan(&seq, &complete, &chunk); err != nil {
			rows.Close()
			return result, err
		}
		if seq != current {
			if why, ok := flush(); !ok {
				rows.Close()
				return fail("%s", why)
			}
			current, text = seq, text[:0]
			if !complete {
				rows.Close()
				return fail("message seq %d is not complete", seq)
			}
		}
		text = append(text, chunk...)
	}
	if err = errors.Join(rows.Err(), rows.Close()); err != nil {
		return result, err
	}
	if why, ok := flush(); !ok {
		return fail("%s", why)
	}
	if result.Messages != expect.Messages.Count {
		return fail("found %d ordered messages, the generator wrote %d", result.Messages, expect.Messages.Count)
	}

	// Pictures: each picture row carries the oracle's hash for its ordinal, and
	// the file on disk hashes to it.
	pics, err := db.QueryContext(ctx, `SELECT picture_hash, media_type FROM message_pictures WHERE chat_id=? ORDER BY seq, position`, expect.Pictures.ChatID)
	if err != nil {
		return result, err
	}
	n := 0
	for pics.Next() {
		var hash, media string
		if err = pics.Scan(&hash, &media); err != nil {
			pics.Close()
			return result, err
		}
		n++
		if want := foundation.FixturePictureHash(n); hash != want || media != "image/png" {
			pics.Close()
			return fail("picture ordinal %d has hash or media type that differs from the oracle", n)
		}
		file, e := os.Open(filepath.Join(profile, "pictures", hash))
		if e != nil {
			pics.Close()
			return fail("picture ordinal %d has no file on disk", n)
		}
		sum := sha256.New()
		_, e = io.Copy(sum, file)
		file.Close()
		if e != nil {
			pics.Close()
			return result, e
		}
		if hex.EncodeToString(sum.Sum(nil)) != hash {
			pics.Close()
			return fail("picture ordinal %d file does not hash to its recorded hash", n)
		}
		result.PictureFiles++
	}
	if err = errors.Join(pics.Err(), pics.Close()); err != nil {
		return result, err
	}
	result.Pictures = n
	if n != expect.Pictures.Pictures {
		return fail("found %d pictures, the generator wrote %d", n, expect.Pictures.Pictures)
	}
	result.Passed = true
	return result, nil
}
