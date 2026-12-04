// Command reopen-seed creates only invented chats in a fresh isolated profile.
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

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
	if err := foundation.InitFresh(ctx, root); err != nil {
		panic(err)
	}
	s, err := foundation.Open(ctx, root)
	if err != nil {
		panic(err)
	}
	defer s.Close()
	for _, provider := range []string{"claude", "codex", "antigravity"} {
		id := "invented-reopen-" + provider
		_, err = s.CreateChat(ctx, foundation.Chat{ID: id, Workspace: os.Args[2], Title: "Invented reopen " + provider})
		if err != nil {
			panic(err)
		}
		if err = s.AttachSession(ctx, foundation.ProviderSession{ID: "attachment-" + provider, ChatID: id, Provider: provider, NativeID: provider + ":invented-native", Model: "fixture"}); err != nil {
			panic(err)
		}
	}
	fmt.Println("seeded three invented active attachments")
}
