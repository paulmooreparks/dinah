package foundation

import "context"

// WithChatAdmission validates the active attachment and registers a provider run
// under the same serializer as switching and deletion. register must only claim
// the local run; it must not reenter serialized operations or perform RPCs.
// Run completion and capture drain must remain independent of this serializer.
func (s *Store) WithChatAdmission(ctx context.Context, id, session string, generation int64, register func(Chat) error) error {
	if id == "" || session == "" || !small(id) || !small(session) || generation < 1 || register == nil {
		return ErrInvalid
	}
	release := switchLocks.Lock(s.root + "\x00" + id)
	defer release()
	if err := ctx.Err(); err != nil {
		return err
	}
	chat, err := s.Chat(ctx, id)
	if err != nil {
		return err
	}
	if chat.Generation != generation || chat.ActiveSessionID != session {
		return ErrSwitchChanged
	}
	if err = chatWritable(ctx, s.db, id); err != nil {
		return err
	}
	return register(chat)
}
