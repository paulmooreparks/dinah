package ollamaagent

import (
	"strings"
	"testing"

	"studio/internal/acp"
)

// A session's systemPrompt, in the append mode the adapter advertises, joins
// the system message it writes; another mode adds nothing.
func TestASystemPromptJoinsTheSystemMessage(t *testing.T) {
	got := withAppended(system("C:/test", true, ""), appendedText(acp.AppendedSystemPrompt("Invented standing text.")))
	if !strings.HasPrefix(got, system("C:/test", true, "")) || !strings.HasSuffix(got, "Invented standing text.") {
		t.Fatalf("the system message is %q", got)
	}
	if appendedText(acp.OverridingSystemPrompt("Not advertised.")) != "" || appendedText(nil) != "" {
		t.Fatal("text was taken from a mode the adapter does not advertise")
	}
}
