package workspaceops

import (
	"context"
	"crypto/hmac"
	"errors"
	"path/filepath"

	"studio/internal/statefile"
)

// NoteRole persists part of a role's receipt while its step runs, such as the
// dispatch obligation before a session is asked for and the chat once the
// program has returned it. It fails when the step is no longer running, so a
// receipt is never written onto an item that another path already settled.
func (s *Service) NoteRole(id, itemID string, change func(*RoleReceipt)) error {
	for {
		r, err := s.journal.Read(id)
		if err != nil {
			return err
		}
		at := itemIndex(r, itemID)
		if at < 0 || r.Items[at].Kind != "role" || r.Items[at].State != "running" {
			return errors.New("the role step is not running")
		}
		_, err = s.journal.Change(id, r.Rev, func(saved *Record) error {
			if saved.Items[at].ID != itemID || saved.Items[at].State != "running" {
				return errors.New("the role step is not running")
			}
			role := saved.Items[at].Role.clone()
			if role == nil {
				role = &RoleReceipt{}
			}
			change(role)
			saved.Items[at].Role = role
			return nil
		})
		// Stop may advance the revision while the step runs; only the receipt
		// write is retried.
		if errors.Is(err, ErrStale) {
			continue
		}
		return err
	}
}

// unsettled reports a role the person must settle: its chat step is unknown,
// or it was left running by a process that ended while the program was being
// asked for a session, and nothing is executing the operation now.
func (s *Service) unsettled(r Record, item Item) bool {
	if item.Kind != "role" || !item.Role.Unsettled() || r.State == "finished" {
		return false
	}
	return item.State == "unknown" || item.State == "running" && !s.executing(r.ID)
}

func itemIndex(r Record, id string) int {
	for i, item := range r.Items {
		if item.ID == id {
			return i
		}
	}
	return -1
}

// Settle records the person's answer for a role whose chat step has an unknown
// outcome: use-chat names the chat that was made, not-made says none was, and
// leave-out declines the role. The first settlement wins; a second, or one
// made against an older revision, is refused as stale. Nothing runs until the
// person resumes the operation.
func (s *Service) Settle(ctx context.Context, id, itemID, resolution, chat, token string) (View, error) {
	if err := ctx.Err(); err != nil {
		return View{}, err
	}
	if _, err := s.journal.path(id); err != nil {
		return View{}, err
	}
	var out Record
	// The execution lock keeps a runner from starting the step while it is
	// settled, so a running item seen here is one a past process left.
	err := statefile.WithLock(filepath.Join(s.journal.Dir, id+".execution"), func() error {
		var err error
		out, err = s.settle(ctx, id, itemID, resolution, chat, token)
		return err
	})
	if err != nil {
		return View{}, err
	}
	return s.view(out), nil
}

func (s *Service) settle(ctx context.Context, id, itemID, resolution, chat, token string) (Record, error) {
	r, err := s.journal.Read(id)
	if err != nil {
		return Record{}, err
	}
	at := itemIndex(r, itemID)
	if at < 0 {
		return Record{}, &Problem{Code: "unknown_item", Reason: "The operation has no such item."}
	}
	item := r.Items[at]
	if item.Kind != "role" || (item.State != "unknown" && item.State != "running") || !item.Role.Unsettled() || r.State == "finished" {
		return Record{}, ErrStale
	}
	if !hmac.Equal([]byte(token), []byte(s.actionToken(r, "settle:"+itemID))) {
		return Record{}, ErrStale
	}
	switch resolution {
	case "use-chat":
		if chat == "" {
			return Record{}, &Problem{Code: "chat_required", Reason: "Choose the chat that was made for the role."}
		}
		for _, other := range r.Items {
			if other.Role != nil && other.Role.Chat == chat {
				return Record{}, &Problem{Code: "chat_refused", Reason: "That chat already belongs to another role of this operation."}
			}
		}
		if s.ports.CheckChat == nil {
			return Record{}, errors.New("settling with a chat is unavailable")
		}
		if err := s.ports.CheckChat(ctx, r, chat); err != nil {
			return Record{}, &Problem{Code: "chat_refused", Reason: "That chat cannot be used for the role: it must be a chat of this workspace that is not on a team."}
		}
	case "not-made", "leave-out":
		if chat != "" {
			return Record{}, &Problem{Code: "invalid_resolution", Reason: "Only use-chat takes a chat."}
		}
	default:
		return Record{}, &Problem{Code: "invalid_resolution", Reason: "The resolution must be use-chat, not-made or leave-out."}
	}
	return s.journal.Change(id, r.Rev, func(saved *Record) error {
		it := &saved.Items[at]
		if it.ID != itemID || (it.State != "unknown" && it.State != "running") || !it.Role.Unsettled() {
			return ErrStale
		}
		if saved.State == "running" {
			saved.State = "needs-attention"
		}
		it.Attempts = append(it.Attempts, ItemAttempt{PlanRevision: it.PlanRevision, Key: it.Key, Precondition: it.Precondition, State: it.State, Resource: it.Resource, Code: it.Code, Reason: it.Reason, Allocation: it.Allocation})
		role := it.Role.clone()
		role.Settled = resolution
		it.Code, it.Reason = "", ""
		switch resolution {
		case "use-chat":
			role.Chat = chat
			it.State = "pending"
		case "not-made":
			role.NotCreated = true
			it.State = "pending"
		case "leave-out":
			it.State = "declined"
			it.Code = "left_out"
			it.Reason = "The person left the role out because its chat step could not be established."
		}
		it.Role = role
		return nil
	})
}
