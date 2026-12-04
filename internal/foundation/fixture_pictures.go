//go:build foundationfixtures

package foundation

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"
	"time"
)

// FixturePictureSide is the edge length, in pixels, of every invented picture.
// The pictures are small gradients, so a rehearsal can hold many of them and
// still run quickly, while each one has distinct content and its own hash.
const FixturePictureSide = 96

// FixturePicturePNG returns the invented picture with the given ordinal. The
// bytes depend only on the ordinal, so a verifier that has never seen the
// store can compute the expected hash of every picture from the ordinal alone.
func FixturePicturePNG(ordinal int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, FixturePictureSide, FixturePictureSide))
	r, g, b := uint8(ordinal*37), uint8(ordinal*91+17), uint8(ordinal*53+101)
	for y := 0; y < FixturePictureSide; y++ {
		for x := 0; x < FixturePictureSide; x++ {
			img.SetRGBA(x, y, color.RGBA{R: r + uint8(x), G: g + uint8(y), B: b + uint8(x^y), A: 255})
		}
	}
	var out bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.NoCompression}
	if err := enc.Encode(&out, img); err != nil {
		panic(err)
	}
	return out.Bytes()
}

// FixturePictureHash is the SHA-256 the store records for FixturePicturePNG.
func FixturePictureHash(ordinal int) string {
	sum := sha256.Sum256(FixturePicturePNG(ordinal))
	return hex.EncodeToString(sum[:])
}

// FixturePictureMessageText is the invented text of the message that carries
// pictures, so a verifier can check the text without reading the store's own
// records of it.
func FixturePictureMessageText(message int) string {
	return fmt.Sprintf("Invented picture message %08d\nEach picture below is a generated gradient.\n", message)
}

type FixturePictureReport struct {
	ChatID         string     `json:"chatId"`
	SessionID      string     `json:"sessionId"`
	Messages       int        `json:"messages"`
	Pictures       int        `json:"pictures"`
	PictureBytes   int64      `json:"pictureBytes,string"`
	First          MessageKey `json:"first"`
	Last           MessageKey `json:"last"`
	ElapsedSeconds float64    `json:"elapsedSeconds"`
}

// FixtureLoadSyntheticPictures appends messages that each carry the given
// number of invented pictures. Picture ordinals run from one in the order
// they are added, so the picture at message m, position p is ordinal
// (m-1)*perMessage+p+1.
func FixtureLoadSyntheticPictures(ctx context.Context, store *Store, workspace string, messages, perMessage int) (report FixturePictureReport, err error) {
	start := time.Now()
	defer func() { report.ElapsedSeconds = time.Since(start).Seconds() }()
	if messages <= 0 || perMessage <= 0 {
		return report, errors.New("fixture picture message and picture counts must be positive")
	}
	chat, err := store.CreateChat(ctx, Chat{ID: "fixture-picture-messages", Workspace: workspace, Title: "Synthetic picture messages"})
	if err != nil {
		return report, err
	}
	report.ChatID, report.SessionID = chat.ID, chat.ID+"-session"
	if err = store.AttachSession(ctx, ProviderSession{ID: report.SessionID, ChatID: chat.ID, Provider: "fixture", NativeID: "invented"}); err != nil {
		return report, err
	}
	ordinal := 0
	for m := 1; m <= messages; m++ {
		key, _, err := store.StartMessage(ctx, MessageInput{ChatID: chat.ID, SessionID: report.SessionID, EventID: fmt.Sprintf("synthetic-picture-%08d", m), Role: "agent", Kind: "text"})
		if err != nil {
			return report, err
		}
		// The message stays open until its text and pictures are in, because a
		// completed message is immutable.
		if err = store.AppendToMessage(ctx, key, "text", strings.NewReader(FixturePictureMessageText(m))); err != nil {
			return report, err
		}
		for p := 0; p < perMessage; p++ {
			ordinal++
			body := FixturePicturePNG(ordinal)
			picture, err := store.AddPicture(ctx, key, "image/png", bytes.NewReader(body))
			if err != nil {
				return report, err
			}
			if want := FixturePictureHash(ordinal); picture.Hash != want {
				return report, fmt.Errorf("picture %d stored as %s, expected %s", ordinal, picture.Hash, want)
			}
			report.Pictures++
			report.PictureBytes += int64(len(body))
		}
		if err = store.CompleteMessage(ctx, key); err != nil {
			return report, err
		}
		if m == 1 {
			report.First = key
		}
		report.Last = key
		report.Messages++
	}
	return report, nil
}
