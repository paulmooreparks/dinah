package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"studio/internal/foundation"
)

func TestFoundationManyPicturesShareHistoryCursor(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	if err := foundation.InitFresh(ctx, root); err != nil {
		t.Fatal(err)
	}
	store, err := foundation.Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	stop, err := store.StartDisplayProjection(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	chat, err := store.CreateChat(ctx, foundation.Chat{ID: strings.Repeat("a", 1024), Workspace: t.TempDir(), Title: "Invented pictures"})
	if err != nil {
		t.Fatal(err)
	}
	if err = store.AttachSession(ctx, foundation.ProviderSession{ID: "pictures-session", ChatID: chat.ID, Provider: "fixture", NativeID: "fixture-native"}); err != nil {
		t.Fatal(err)
	}
	if _, err = store.AppendMessage(ctx, foundation.MessageInput{ChatID: chat.ID, SessionID: "pictures-session", EventID: "earlier-text", Role: "you", Text: strings.NewReader("An earlier invented message")}); err != nil {
		t.Fatal(err)
	}
	key, _, err := store.StartMessage(ctx, foundation.MessageInput{ChatID: chat.ID, SessionID: "pictures-session", EventID: "pictures", Role: "you"})
	if err != nil {
		t.Fatal(err)
	}
	png, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVQIHWP4z8DwHwAFgAI/ScLbtAAAAABJRU5ErkJggg==")
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 83; i++ {
		if _, err = store.AddPicture(ctx, key, "image/png", bytes.NewReader(png)); err != nil {
			t.Fatal(err)
		}
	}
	if err = store.CompleteMessage(ctx, key); err != nil {
		t.Fatal(err)
	}
	app := &App{foundation: store}
	page, err := app.ReadChatDisplay(chat.ID)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	parts := 0
	var imageURL string
	for {
		encoded, err := json.Marshal(page)
		if err != nil || len(encoded) > 256<<10 {
			t.Fatal("page budget", len(encoded), err)
		}
		for _, m := range page.Messages {
			count += len(m.Images)
			for _, image := range m.Images {
				if image.Width != 1 || image.Height != 1 {
					t.Fatal("picture layout dimensions missing", image)
				}
			}
			if len(m.Images) > 0 {
				imageURL = m.Images[0].URL
			}
		}
		parts++
		if !page.HasBefore {
			break
		}
		if parts > 8 {
			t.Fatal("cursor did not end")
		}
		page, err = app.ReadChatDisplayBefore(chat.ID, page.Before)
		if err != nil {
			t.Fatal(err)
		}
	}
	if count != 83 || parts != 4 {
		t.Fatal("picture references lost", count, parts)
	}
	var exported bytes.Buffer
	if err = app.writeFoundationMarkdown(ctx, chat, &exported); err != nil {
		t.Fatal(err)
	}
	if strings.Count(exported.String(), "![Attached image](file:") != 83 {
		t.Fatal("picture export lost a reference")
	}
	r := httptest.NewRequest(http.MethodGet, imageURL, nil)
	w := httptest.NewRecorder()
	app.foundationPicture(w, r)
	body, _ := io.ReadAll(w.Result().Body)
	if w.Code != 200 || !bytes.Equal(body, png) {
		t.Fatal("protected file stream differs", w.Code)
	}
	if w.Header().Get("Content-Type") != "image/png" {
		t.Fatal("picture media type", w.Header())
	}
	r = httptest.NewRequest(http.MethodGet, imageURL, nil)
	r.Header.Set("Range", "bytes=0-7")
	w = httptest.NewRecorder()
	app.foundationPicture(w, r)
	if w.Code != http.StatusPartialContent || !bytes.Equal(w.Body.Bytes(), png[:8]) {
		t.Fatal("picture range stream", w.Code)
	}
	r = httptest.NewRequest(http.MethodGet, strings.Replace(imageURL, "chat="+chat.ID, "chat=other", 1), nil)
	w = httptest.NewRecorder()
	app.foundationPicture(w, r)
	if w.Code == 200 {
		t.Fatal("cross-chat picture access")
	}
}
