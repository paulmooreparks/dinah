// Command restore-seed creates invented multi-batch history in a fresh profile.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"

	"studio/internal/foundation"
)

func main() {
	if len(os.Args) != 3 {
		panic("supply fresh profile and workspace")
	}
	root, _ := filepath.Abs(os.Args[1])
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		panic("profile must be fresh")
	}
	ctx := context.Background()
	must(foundation.InitFresh(ctx, root))
	s, err := foundation.Open(ctx, root)
	must(err)
	defer s.Close()
	_, err = s.CreateChat(ctx, foundation.Chat{ID: "invented-restore", Workspace: os.Args[2], Title: "Invented restore"})
	must(err)
	must(s.AttachSession(ctx, foundation.ProviderSession{ID: "invented-attachment", ChatID: "invented-restore", Provider: "claude", NativeID: "claude:invented-native", Model: "fixture"}))
	var picture bytes.Buffer
	im := image.NewRGBA(image.Rect(0, 0, 100, 60))
	for y := 0; y < 60; y++ {
		for x := 0; x < 100; x++ {
			im.Set(x, y, color.RGBA{38, 119, 108, 255})
		}
	}
	must(png.Encode(&picture, im))
	for i := 1; i <= 64; i++ {
		role, text := "agent", fmt.Sprintf("Invented saved row %d. ", i)+strings.Repeat("Complete saved paragraph. ", 100)
		var metadata json.RawMessage
		if i == 49 || i == 50 {
			role = "tool"
			text = "Invented picture result\nStatus: completed\n\nInvented tool output"
			metadata = json.RawMessage(`{"hostTurn":1}`)
		}
		key, _, err := s.StartMessage(ctx, foundation.MessageInput{ChatID: "invented-restore", SessionID: "invented-attachment", EventID: fmt.Sprint("invented-", i), Role: role, Metadata: metadata, Text: strings.NewReader(text)})
		must(err)
		must(s.AppendToMessage(ctx, key, "text", strings.NewReader(text)))
		if role == "tool" {
			_, err = s.AddPicture(ctx, key, "image/png", bytes.NewReader(picture.Bytes()))
			must(err)
		}
		must(s.CompleteMessage(ctx, key))
	}
	fmt.Println("seeded 64 invented rows including paired tool pictures")
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}
