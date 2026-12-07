package main

import (
	"context"
	"database/sql"
	"errors"
	"testing"
)

func TestFoundationDeleteRequiresValidTokenAndRefusesWhileBusy(t *testing.T) {
	a, store, _ := openFoundationDeleteTestApp(t)
	info, err := a.NewSessionAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := a.session(info.ID)
	if s == nil {
		t.Fatal("expected live session")
	}
	before, err := store.Chat(context.Background(), info.ID)
	if err != nil {
		t.Fatal(err)
	}

	// A busy or switching chat is refused safely across all public delete routes.
	s.SetSwitching(true)
	view, err := a.OrgChartActions(info.ID)
	if err != nil {
		t.Fatalf("other actions could not be read: %v", err)
	}
	for _, action := range view.Actions {
		if action.Kind == "delete_chat" {
			t.Fatal("deletion offered while chat is switching")
		}
	}
	found := false
	for _, action := range view.Unavailable {
		if action.Kind == "delete_chat" && action.Reason != "" {
			found = true
		}
	}
	if !found {
		t.Fatal("missing deletion refusal reason while switching")
	}
	for _, remove := range []func(string) error{a.RemoveChat, a.DeleteSession, a.HideSession} {
		err = remove(info.ID)
		var refused *chatCleanupRefusal
		if !errors.As(err, &refused) {
			t.Fatalf("public delete did not refuse safely while switching: %v", err)
		}
	}

	// Once idle, a forged org-chart token still refuses without altering the chat.
	s.SetSwitching(false)
	result, err := a.ApplyOrgChartAction(OrgChartActionRequest{Kind: "delete_chat", ChatID: info.ID, Token: "invented-forged-token"})
	if err != nil || result.Status != "refused" {
		t.Fatalf("chart delete with forged token did not refuse: %+v, %v", result, err)
	}
	after, err := store.Chat(context.Background(), info.ID)
	if err != nil || before != after {
		t.Fatalf("refusal changed chat: %+v -> %+v, %v", before, after, err)
	}

	// With the valid action token, delete_chat stages the chat in the Recycle Bin.
	view, err = a.OrgChartActions(info.ID)
	if err != nil {
		t.Fatal(err)
	}
	token := ""
	for _, action := range view.Actions {
		if action.Kind == "delete_chat" {
			token = action.Token
			break
		}
	}
	if token == "" {
		t.Fatalf("expected delete_chat action for idle chat: %+v", view)
	}
	applied, err := a.ApplyOrgChartAction(OrgChartActionRequest{Kind: "delete_chat", ChatID: info.ID, Token: token})
	if err != nil || applied.Status != "succeeded" {
		t.Fatalf("chart delete failed: %+v, %v", applied, err)
	}
	if _, err = store.Chat(context.Background(), info.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("chat remained active after chart delete: %v", err)
	}
}
