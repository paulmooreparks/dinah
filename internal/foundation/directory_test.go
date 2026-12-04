package foundation

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestFoundationDirectoryPagesAndPredicates(t *testing.T) {
	store, _ := newTestStore(t)
	ctx := context.Background()
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).Format(time.RFC3339Nano)
	for n := 0; n < 250; n++ {
		workspace := "C:/Invented/One"
		if n%2 != 0 {
			workspace = "C:/Invented/Two"
		}
		title := fmt.Sprintf("Chat %03d", n)
		if n == 249 {
			title = "Rare Match Beyond The First Page"
		}
		if _, err := store.CreateChat(ctx, Chat{ID: fmt.Sprintf("directory-%03d", n), Workspace: workspace, Title: title, UpdatedAt: at}); err != nil {
			t.Fatal(err)
		}
	}
	seen := map[string]bool{}
	q := DirectoryQuery{Workspace: "c:\\invented\\two\\"}
	for {
		page, err := store.ReadDirectory(ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		if len(page.Chats) > 100 {
			t.Fatal("unbounded catalog")
		}
		for _, chat := range page.Chats {
			if seen[chat.ID] {
				t.Fatal("duplicate cursor row")
			}
			seen[chat.ID] = true
		}
		if !page.HasMore {
			break
		}
		q.After = page.After
	}
	if len(seen) != 125 {
		t.Fatal("workspace predicate applied after limit", len(seen))
	}
	page, err := store.ReadDirectory(ctx, DirectoryQuery{Filter: "rare match"})
	if err != nil || len(page.Chats) != 1 || page.Chats[0].ID != "directory-249" {
		t.Fatal("filter applied after page limit", page, err)
	}
	page, err = store.ReadDirectory(ctx, DirectoryQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.ReadDirectory(ctx, DirectoryQuery{After: page.After, Filter: "changed"}); err == nil {
		t.Fatal("cursor crossed a changed filter")
	}
	if err = store.SetTitle(ctx, "directory-249", "Renamed result"); err != nil {
		t.Fatal(err)
	}
	page, err = store.ReadDirectory(ctx, DirectoryQuery{Filter: "renamed"})
	if err != nil || len(page.Chats) != 1 {
		t.Fatal("rename did not update search metadata", page, err)
	}
	if _, err = store.CreateChat(ctx, Chat{ID: "newest-chat", Workspace: "C:/Invented/One", Title: "New chat"}); err != nil {
		t.Fatal(err)
	}
	page, err = store.ReadDirectory(ctx, DirectoryQuery{})
	if err != nil || page.Chats[0].ID != "newest-chat" {
		t.Fatal("new chat activity order", page, err)
	}
}
