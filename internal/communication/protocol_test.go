package communication

import (
	"strings"
	"testing"
)

// A chat waiting on a subagent in the foreground makes no tool calls, so a
// steer from the person waits until the subagent finishes. Every chat is told
// to run subagents in the background where its tools offer that.
func TestChatsAreToldToRunSubagentsInTheBackground(t *testing.T) {
	text := Window("Paul")
	for _, want := range []string{
		"run it in the background when your tools offer that, so Paul can steer you while it works",
		"the Agent tool's run_in_background, left at its default of true",
		"only when your very next step depends on its result and nothing else could happen meanwhile",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the window text lacks %q", want)
		}
	}
}

// Every chat distinguishes person decisions from results and notices.
func TestChatsAreToldHowToAskForPersonDecisions(t *testing.T) {
	text := Window("Paul")
	for _, want := range []string{
		"For a decision only Paul can make, use the ask_person tool of the dinah-bus server with a recommendation for each question",
		"Put paul in actionRecipients for results and notices that need Paul's attention",
		"Writing a name or @ in the body routes nothing",
		"Address a group post to the member it is for",
		"A handoff, blocker, result requiring review, question or decision request always names its recipient",
		"omitted or empty action recipients is a passive notice and wakes nobody",
		"Passive notices and automatic team copies wait for the next independently started turn",
		"end your turn with one short line in your own chat that says so",
		"Never end a turn with no words at all",
		"mentions is a legacy alias and cannot be combined",
		"routine internal traffic needs no narration",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the window text lacks %q", want)
		}
	}
}
