package claudeagent

import "studio/internal/acp"

// A bare session.
//
// A judgement is one small question, and Claude Code gave it what it gives
// every session: its instructions for a coding agent, the schemas of its
// tools, and the person's own settings with their instructions, servers and
// hooks. A judgement through Claude cost about 42,800 tokens whatever was
// asked (the judgement records, November 2026). A bare session leaves that
// out. Its instructions replace Claude Code's through ACP's documented
// systemPrompt in override mode, sent when the adapter advertises it
// (BareSystemPrompt; https://agentclientprotocol.com/protocol/v1/session-setup,
// System Prompt). Two options of the Agent SDK go in the session request's
// _meta.claudeCode.options: settingSources as an empty list, which the SDK
// documents as disabling user, project and local settings
// (https://code.claude.com/docs/en/agent-sdk/typescript, Options), and tools.
// The system prompt went there as well until 9 December 2026, when Dinah
// found that the adapter's README does not document it.
//
// An empty list of tools removes the tools' schemas, which were about
// 34,000 of the tokens: with it the same question cost 911. The
// documentation says tools takes a list of tool names and does not say what
// an empty list does. Paul decided on 20 November 2026 to use it all the
// same for judgement calls, which are meant to be quick and are not
// critical. If a later release treats an empty list otherwise, the opt-in
// live test shows it as a jump in what a bare session uses.

// bareInstructions take the place of Claude Code's instructions.
const bareInstructions = "Answer the one message you are given, in the form it asks for. Use no tools and take no action."

// BareMeta is the _meta of a session request for one question that is to be
// answered from the question alone.
func BareMeta() map[string]any {
	return map[string]any{"claudeCode": map[string]any{"options": map[string]any{
		"tools":          []string{},
		"settingSources": []string{},
	}}}
}

// BareSystemPrompt is the systemPrompt of that request: the bare
// instructions in place of Claude Code's when the adapter advertises
// override mode, added to them when it advertises only append, and nil when
// it advertises neither.
func BareSystemPrompt(caps acp.AgentCapabilities) *acp.SystemPrompt {
	switch {
	case caps.SystemPromptOverride():
		return acp.OverridingSystemPrompt(bareInstructions)
	case caps.SystemPromptAppend():
		return acp.AppendedSystemPrompt(bareInstructions)
	}
	return nil
}
