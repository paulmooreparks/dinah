//go:build foundationfixtures

package foundation

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"testing"
)

func TestFoundationFixturePicturesAreDeterministicAndDistinct(t *testing.T) {
	seen := map[string]int{}
	for ordinal := 1; ordinal <= 200; ordinal++ {
		body := FixturePicturePNG(ordinal)
		if !bytes.Equal(body, FixturePicturePNG(ordinal)) {
			t.Fatalf("picture %d is not deterministic", ordinal)
		}
		if !bytes.HasPrefix(body, []byte("\x89PNG\r\n\x1a\n")) {
			t.Fatalf("picture %d is not a PNG", ordinal)
		}
		hash := FixturePictureHash(ordinal)
		if other, ok := seen[hash]; ok {
			t.Fatalf("pictures %d and %d share hash %s", other, ordinal, hash)
		}
		seen[hash] = ordinal
	}
}

func TestFoundationFixturePicturesRoundTripThroughTheStore(t *testing.T) {
	store, _ := engineFixtureStore(t)
	const messages, perMessage = 7, 3
	report, err := FixtureLoadSyntheticPictures(t.Context(), store, t.TempDir(), messages, perMessage)
	if err != nil {
		t.Fatal(err)
	}
	if report.Messages != messages || report.Pictures != messages*perMessage {
		t.Fatalf("report counts %+v", report)
	}
	ordinal := 0
	for m := 1; m <= messages; m++ {
		key := MessageKey{ChatID: report.ChatID, Seq: report.First.Seq + int64(m-1)}
		pictures, more, err := store.PicturesBefore(t.Context(), key, perMessage+1)
		if err != nil {
			t.Fatal(err)
		}
		if more || len(pictures) != perMessage {
			t.Fatalf("message %d has %d pictures, more=%v", m, len(pictures), more)
		}
		for p, picture := range pictures {
			ordinal++
			if picture.MediaType != "image/png" || picture.Position != int64(p) {
				t.Fatalf("message %d picture %d metadata %+v", m, p, picture)
			}
			// Read the stored file back and hash it here, without using the hash
			// the store recorded, so the check does not trust the store's own record.
			file, err := store.OpenPicture(t.Context(), key, picture.Hash)
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(file)
			file.Close()
			if err != nil {
				t.Fatal(err)
			}
			sum := sha256.Sum256(body)
			if got := hex.EncodeToString(sum[:]); got != FixturePictureHash(ordinal) || !bytes.Equal(body, FixturePicturePNG(ordinal)) {
				t.Fatalf("message %d picture %d content does not match ordinal %d", m, p, ordinal)
			}
		}
	}
}

func TestFoundationFixturePicturesRejectNonPositiveCounts(t *testing.T) {
	store, _ := engineFixtureStore(t)
	if _, err := FixtureLoadSyntheticPictures(t.Context(), store, t.TempDir(), 0, 1); err == nil {
		t.Fatal("zero messages must be refused")
	}
	if _, err := FixtureLoadSyntheticPictures(t.Context(), store, t.TempDir(), 1, 0); err == nil {
		t.Fatal("zero pictures per message must be refused")
	}
}
