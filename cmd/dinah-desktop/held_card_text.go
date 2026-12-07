package main

import "studio/internal/providers"

// Every sentence of the card for messages held because a chat did not open is
// here, so its wording changes in one place. The Software Director proposed it
// to Paul on 6 December 2026; his ruling on the final sentences is awaited. The
// card carries no identifiers; the log keeps them.

// heldCardTitle is the card's title for the chat whose messages are held.
func heldCardTitle(chat string) string { return "Messages Held for " + chat }

// heldCardBody says why the chat did not open, by the opening's stage, and how
// many messages wait. An opening that failed is a provider that could not be
// started; one that never finished is a provider that did not answer.
func heldCardBody(provider string, count int, stage string) string {
	agent := "The agent"
	if provider != "" {
		agent = providers.Name(provider)
	}
	reason := agent + " did not answer when the chat was opened."
	if stage == "failed" {
		reason = agent + " could not be started. Check that it is installed and signed in."
	}
	waiting := "No messages are waiting."
	if count > 0 {
		waiting = pendingWords(count)
	}
	return reason + " " + waiting
}
