# Hidden Decisions failure evidence

The hidden Decisions fixture records each prompt and helper result in agent.jsonl, but the hosted artifact list and hidden stress runner omitted that file. A missing request therefore left no retained record that could distinguish a prompt that never reached the agent, an MCP connection failure or an ask_person error.

Both named evidence lists now include agent.jsonl. The isolated fixture contains invented content only. Homes, copied executables and other files remain excluded. The failure contract verifies the file's exact content survives retention and unrelated files remain excluded; a workflow contract checks that the hosted artifact list names it. Both contracts failed before the change and pass after it. The vulnguard package passes.

This change supplies evidence and changes no assertion, deadline or request behavior. The cause of the missing seventh request remains unconfirmed. The Integrator should receive this branch before starting the approved hosted stress reproduction. The guard and commit scan results accompany the handoff.
