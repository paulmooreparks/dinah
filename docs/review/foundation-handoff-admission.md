# Controlled handoff prompt admission

The frozen integration rejected the first controlled handoff before native dispatch. The active target had committed at generation two with deleting equal to zero. The application guard interpreted the live Switching flag as ErrChatDeleting, even though the switch deliberately retained that flag until its first submission.

Switching excludes new ordinary provider-run registration through the existing operation serializer and Conversation admission gate. It does not establish durable deletion. A previously registered runner may finish while a lifecycle operation drains it, and the controlled first handoff runs inside the operation scope already held by Store.Switch.

The pre-prompt guard must validate durable chat availability, active provider-session identity and generation, the current application Conversation owner, and session/native/provider ownership. It must preserve ErrChatDeleting for a durable tombstone and ErrSwitchChanged for stale attachment or owner. It must not acquire the per-chat operation serializer, because the controlled switch owns it through the Send callback. Runner completion remains independent of that serializer.

Regression coverage exercises the production switch factory and runner boundary with invented provider transports, ordinary registration refusal while Switching, durable deletion without a live flag, stale generation and replaced Conversation owner. The preserved provider-receiving failure remains separate from synthetic verification. A corrected source result requires independent review and a new integrated freeze before actual-provider receiving resumes.
