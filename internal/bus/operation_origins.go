package bus

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// operationOriginsTable keys what a personally confirmed workspace operation
// made on the bus. The row is written in the same transaction as the room or
// message it records, so a retry after an interruption finds either both or
// neither (docs/design/wizard-host-contract.md, Table 7, step 8). The table is
// additive and is made when first used; it changes no schema version, and an
// older build that opens the database ignores it.
const operationOriginsTable = `CREATE TABLE IF NOT EXISTS operation_origins (
	origin     TEXT PRIMARY KEY,
	kind       TEXT NOT NULL,
	resource   TEXT NOT NULL,
	created_at TEXT NOT NULL
)`

// ErrGroupTitleTaken refuses a keyed group whose title another group has. A
// keyed group never joins a room it did not make.
var ErrGroupTitleTaken = errors.New("another group chat already has this title")

func operationOrigin(t *sql.Tx, origin string) (kind, resource string, err error) {
	if _, err := t.Exec(operationOriginsTable); err != nil {
		return "", "", err
	}
	err = t.QueryRow(`SELECT kind, resource FROM operation_origins WHERE origin = ?`, origin).Scan(&kind, &resource)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", ErrNotFound
	}
	return kind, resource, err
}

// OperationOrigin reads what an operation step with this origin made: a
// group's key or a message's ID. It returns ErrNotFound when the step has not
// made anything, which is proof, since the row and its effect commit together.
func (b *Bus) OperationOrigin(ctx context.Context, origin string) (kind, resource string, err error) {
	if strings.TrimSpace(origin) == "" {
		return "", "", errors.New("an operation origin is required")
	}
	err = b.tx(ctx, func(t *sql.Tx) error {
		kind, resource, err = operationOrigin(t, origin)
		return err
	})
	return kind, resource, err
}

// CreateKeyedGroup makes a group chat for an operation step with the person
// and the given member chats, or returns the group that the same origin
// already made. A title that another group has is refused rather than joined.
//
// turnBudget is the group's turn limit, or NoTurnBudget for none.
func (b *Bus) CreateKeyedGroup(ctx context.Context, origin, title string, members []string, turnBudget int) (key string, created bool, err error) {
	if turnBudget < NoTurnBudget {
		turnBudget = NoTurnBudget
	}
	title = strings.Join(strings.Fields(strings.TrimPrefix(strings.TrimSpace(title), "#")), " ")
	if strings.TrimSpace(origin) == "" || title == "" {
		return "", false, errors.New("a keyed group needs an origin and a title")
	}
	err = b.tx(ctx, func(t *sql.Tx) error {
		kind, resource, err := operationOrigin(t, origin)
		if err == nil {
			if kind != "group" {
				return fmt.Errorf("the operation origin belongs to a %s", kind)
			}
			key, created = resource, false
			return nil
		}
		if !errors.Is(err, ErrNotFound) {
			return err
		}
		if _, _, err := findGroup(t, title); err == nil {
			return ErrGroupTitleTaken
		} else if !errors.Is(err, ErrNotFound) {
			return err
		}
		seen := map[string]bool{}
		var chats []chat
		for _, m := range members {
			c, err := joinable(t, m)
			if err != nil {
				return err
			}
			if !seen[c.id] {
				seen[c.id] = true
				chats = append(chats, c)
			}
		}
		key = groupKey(t, title)
		if _, err := t.Exec(`INSERT INTO rooms (name, title, created_at, turn_budget) VALUES (?, ?, ?, ?)`, key, title, b.stamp(), turnBudget); err != nil {
			return err
		}
		for _, c := range chats {
			if _, err := t.Exec(`INSERT INTO room_members (room, member_kind, member) VALUES (?, 'session', ?)`, key, c.id); err != nil {
				return err
			}
		}
		if _, err := t.Exec(`INSERT INTO room_members (room, member_kind, member) VALUES (?, 'human', ?)`, key, Human); err != nil {
			return err
		}
		if _, err := t.Exec(`INSERT INTO operation_origins (origin, kind, resource, created_at) VALUES (?, 'group', ?, ?)`, origin, key, b.stamp()); err != nil {
			return err
		}
		created = true
		return nil
	})
	if err != nil {
		return "", false, err
	}
	return key, created, nil
}

// SendKeyedFromPerson sends text from the person to one chat, once for an
// origin. A second call with the same origin returns the first message's ID
// and sends nothing.
func (b *Bus) SendKeyedFromPerson(ctx context.Context, origin, chatID, text string) (id int64, sent bool, err error) {
	if strings.TrimSpace(origin) == "" || strings.TrimSpace(chatID) == "" {
		return 0, false, errors.New("a keyed message needs an origin and a chat")
	}
	if strings.TrimSpace(text) == "" {
		return 0, false, errors.New("the message is empty")
	}
	person := b.PersonName()
	err = b.tx(ctx, func(t *sql.Tx) error {
		kind, resource, err := operationOrigin(t, origin)
		if err == nil {
			if kind != "message" {
				return fmt.Errorf("the operation origin belongs to a %s", kind)
			}
			id, err = strconv.ParseInt(resource, 10, 64)
			return err
		}
		if !errors.Is(err, ErrNotFound) {
			return err
		}
		c, err := joinable(t, chatID)
		if err != nil {
			return err
		}
		r := chatResolved(c.id, c.display())
		if err := mentionList(t, Sender{}, &r, nil, person); err != nil {
			return err
		}
		if id, err = b.insertMessage(t, Sender{}, "text", r, 0, text, "", "", nil); err != nil {
			return err
		}
		if _, err := t.Exec(`INSERT INTO operation_origins (origin, kind, resource, created_at) VALUES (?, 'message', ?, ?)`, origin, strconv.FormatInt(id, 10), b.stamp()); err != nil {
			return err
		}
		sent = true
		return nil
	})
	if err != nil {
		return 0, false, err
	}
	return id, sent, nil
}
