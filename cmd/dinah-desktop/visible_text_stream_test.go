package main

import (
	"strings"
	"studio/internal/appletcontext"
	"testing"
)

func TestVisibleConversationStreamMatchesWholeFilter(t *testing.T) {
	for _, width := range []int{26, 128} {
		token := appletcontext.Prefix + strings.Repeat("A", width) + "." + strings.Repeat("B", width)
		for _, prefixBytes := range []int{0, 255, 512, 4096} {
			prefix := strings.Repeat("x", prefixBytes)
			for split := 1; split < len(token); split++ {
				stream := newVisibleConversationText()
				raw := prefix
				for _, part := range []string{token[:split], token[split:], " tail"} {
					raw += part
					if got, want := stream.Apply(raw), visibleConversationText(raw); got != want {
						t.Fatalf("width=%d prefix=%d split=%d: got %q, want %q", width, prefixBytes, split, got, want)
					}
				}
			}
		}
	}
	for _, marker := range []string{appletContextHeading, continuationContextHeading, "[Dinah chat: abc]", "[Dinah turn: xyz]"} {
		for split := 1; split < len(marker); split++ {
			stream := newVisibleConversationText()
			raw := strings.Repeat("x", 4096)
			for _, part := range []string{marker[:split], marker[split:], " hidden", " later"} {
				raw += part
				if got, want := stream.Apply(raw), visibleConversationText(raw); got != want {
					t.Fatalf("marker=%q split=%d: got %q, want %q", marker, split, got, want)
				}
			}
		}
	}
}

func TestVisibleConversationStreamPreservesComposedRedaction(t *testing.T) {
	stream := newVisibleConversationText()
	raw := strings.Repeat("x", 4096)
	parts := []string{appletcontext.Prefix + strings.Repeat("A", 26)}
	for range 100 {
		parts = append(parts, "[Dinah chat: abc]")
	}
	parts = append(parts, "."+strings.Repeat("B", 26))
	for _, part := range parts {
		raw += part
		if got, want := stream.Apply(raw), visibleConversationText(raw); got != want {
			t.Fatal("marker removal changed token redaction")
		}
	}
}
