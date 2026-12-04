//go:build foundationfixtures

package main

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"studio/internal/foundation"
	"testing"
)

// This fixture is opt-in, synthetic and confined to an unused TEMP directory.
func TestFoundationBrowserPictureProfile(t *testing.T) {
	root := os.Getenv("DINAH_FOUNDATION_PICTURE_FIXTURE")
	if root == "" {
		t.Skip("no owned browser fixture requested")
	}
	rel, err := filepath.Rel(os.TempDir(), root)
	if err != nil || !filepath.IsAbs(root) || strings.HasPrefix(rel, "..") || rel == "." {
		t.Fatal("fixture must be an unused TEMP directory")
	}
	if err = os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err = foundation.InitFresh(ctx, root); err != nil {
		t.Fatal(err)
	}
	store, err := foundation.Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	workspace := filepath.Join(root, "workspace")
	if err = os.Mkdir(workspace, 0700); err != nil {
		t.Fatal(err)
	}
	chat, err := store.CreateChat(ctx, foundation.Chat{ID: "fixture-pictures", Workspace: workspace, Title: "Invented picture chat"})
	if err != nil {
		t.Fatal(err)
	}
	if err = store.AttachSession(ctx, foundation.ProviderSession{ID: "pictures-session", ChatID: chat.ID, Provider: "fixture", NativeID: "invented-picture-native"}); err != nil {
		t.Fatal(err)
	}
	if _, err = store.AppendMessage(ctx, foundation.MessageInput{ChatID: chat.ID, SessionID: "pictures-session", EventID: "earlier-text", Role: "you", Text: strings.NewReader("An earlier invented message")}); err != nil {
		t.Fatal(err)
	}
	key, _, err := store.StartMessage(ctx, foundation.MessageInput{ChatID: chat.ID, SessionID: "pictures-session", EventID: "pictures", Role: "you", Text: strings.NewReader("Pictures in one message")})
	if err != nil {
		t.Fatal(err)
	}
	for n := 0; n < 83; n++ {
		img := image.NewNRGBA(image.Rect(0, 0, 400, 240))
		for y := 0; y < 240; y++ {
			for x := 0; x < 400; x++ {
				img.SetNRGBA(x, y, color.NRGBA{R: uint8(x + n*7), G: uint8(y + n*13), B: uint8(n * 3), A: 255})
			}
		}
		var data bytes.Buffer
		if err = png.Encode(&data, img); err != nil {
			t.Fatal(err)
		}
		if _, err = store.AddPicture(ctx, key, "image/png", &data); err != nil {
			t.Fatal(err)
		}
	}
	if err = store.CompleteMessage(ctx, key); err != nil {
		t.Fatal(err)
	}
}
