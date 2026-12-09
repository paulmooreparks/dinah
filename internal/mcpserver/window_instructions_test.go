package mcpserver

import (
	"strings"
	"testing"

	"studio/internal/communication"
)

// A window chat's server no longer repeats the rules for talking with other
// chats, which reach the chat once per session with its standing
// instructions; it says where they are.
func TestAWindowChatsServerDoesNotRepeatTheCommunicationRules(t *testing.T) {
	s := &Server{window: true}
	text := s.delivery("Paul")
	if strings.Contains(text, communication.Window("Paul")) || strings.Contains(text, "Chat Communication]") {
		t.Fatalf("the window server repeats the communication rules:\n%s", text)
	}
	if !strings.Contains(text, "standing instructions") {
		t.Fatalf("the window server does not say where the rules are:\n%s", text)
	}
}
