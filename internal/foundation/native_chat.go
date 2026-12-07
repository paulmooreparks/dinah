package foundation

import "context"

// ChatForNativeSession returns the chat a provider's own session is attached
// to. A caller that kept only the provider's session ID, such as a receipt
// written when the provider answered and before the chat was registered, uses
// it to find the chat. It returns sql.ErrNoRows when no available chat has
// that session.
func (s *Store) ChatForNativeSession(ctx context.Context, provider, native string) (string, error) {
	var chat string
	err := s.db.QueryRowContext(ctx, "SELECT chat_id FROM provider_sessions WHERE provider=? AND native_id=? ORDER BY rowid DESC LIMIT 1", provider, native).Scan(&chat)
	if err == nil {
		err = chatAvailable(ctx, s.db, chat)
	}
	if err != nil {
		return "", err
	}
	return chat, nil
}
