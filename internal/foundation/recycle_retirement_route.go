package foundation

import "context"

type RecycleRetirementRoute struct {
	Recipient string
	Owns      bool
	Successor string
	Dormant   bool
}

// RecycleFinalRoute is a bounded cleanup plan. The host serializes person-only
// cleanup mutations and applies this bus action before local ownership release.
func (s *Store) RecycleFinalRoute(ctx context.Context, id, token string) (RecycleRetirementRoute, error) {
	var route RecycleRetirementRoute
	root, owns, err := s.RecycleRecipient(ctx, id, token)
	if err != nil {
		return route, err
	}
	route.Recipient, route.Owns = root, owns
	if !owns {
		return route, nil
	}
	segments, err := historySegments(ctx, s.db, id, 0)
	if err != nil {
		return route, err
	}
	for i := len(segments) - 2; i >= 0; i-- {
		var active, restorable bool
		err = s.db.QueryRowContext(ctx, `SELECT visible=1 AND deleting=0,EXISTS(SELECT 1 FROM chat_recycle r WHERE r.chat_id=c.id AND r.phase IN ('retaining','retained','restoring','restored_cleanup')) FROM chats c WHERE id=?`, segments[i].ChatID).Scan(&active, &restorable)
		if err != nil {
			return route, err
		}
		if active {
			route.Successor = segments[i].ChatID
			return route, nil
		}
		route.Dormant = route.Dormant || restorable
	}
	return route, nil
}
