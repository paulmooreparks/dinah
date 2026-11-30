package bus

import (
	"context"
	"database/sql"
	"errors"
)

// TemplatePreparationView contains saved local metadata, including ended chats.
// It deliberately has no message, history, trust or attachment data.
type TemplatePreparationView struct {
	Sessions   []Session
	Members    []TeamMember
	Rooms      []Room
	Allowances []TemplatePreparationAllowance
	RoleRemits []TemplatePreparationRoleRemit
}

type TemplatePreparationRoleRemit struct {
	Session string
	Remit   string
}

type TemplatePreparationAllowance struct {
	Lead      string
	Provider  string
	Allowance int
}

var ErrPreparationMetadataLimit = errors.New("template preparation metadata exceeds its bounded snapshot")

// TemplatePreparationMetadata reads one metadata transaction on an existing bus.
// Each collection has at most 2000 rows and all selected text totals 16 MiB.
// Preflight lengths prevent loading an oversized stored remit into the host.
func (b *Bus) TemplatePreparationMetadata(ctx context.Context) (TemplatePreparationView, error) {
	out := TemplatePreparationView{Sessions: []Session{}, Members: []TeamMember{}, Rooms: []Room{}}
	tx, err := b.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	checks := []string{
		`SELECT count(*),coalesce(sum(length(CAST(r.session AS BLOB))+length(CAST(r.remit AS BLOB))),0) FROM team_role_remits r JOIN sessions s ON s.id=r.session AND s.removed_at IS NULL WHERE NOT EXISTS (SELECT 1 FROM team_members tm JOIN sessions parent ON parent.id=tm.lead AND parent.removed_at IS NULL WHERE tm.member=r.session)`,
		`SELECT count(*),coalesce(sum(length(CAST(s.id AS BLOB))+length(CAST(s.workspace AS BLOB))+length(CAST(w.path AS BLOB))+length(CAST(w.name AS BLOB))+length(CAST(w.label AS BLOB))+length(CAST(s.title AS BLOB))+length(CAST(s.started_at AS BLOB))+length(CAST(s.last_seen AS BLOB))),0) FROM sessions s JOIN workspaces w ON w.key=s.workspace WHERE s.removed_at IS NULL`,
		`SELECT count(*),coalesce(sum(length(CAST(tm.member AS BLOB))+length(CAST(tm.lead AS BLOB))+length(CAST(tm.since AS BLOB))+length(CAST(coalesce((SELECT remit FROM team_role_remits WHERE session=tm.member),tm.remit) AS BLOB))),0) FROM team_members tm JOIN sessions m ON m.id=tm.member AND m.removed_at IS NULL JOIN sessions l ON l.id=tm.lead AND l.removed_at IS NULL`,
		`SELECT count(*),coalesce(sum(length(CAST(name AS BLOB))+length(CAST(title AS BLOB))+length(CAST(lead AS BLOB))),0) FROM rooms`,
		`SELECT count(*),coalesce(sum(length(CAST(rm.room AS BLOB))+length(CAST(rm.member_kind AS BLOB))+length(CAST(rm.member AS BLOB))),0) FROM room_members rm LEFT JOIN sessions s ON rm.member_kind='session' AND s.id=rm.member WHERE rm.member_kind='human' OR (s.id IS NOT NULL AND s.removed_at IS NULL)`,
		`SELECT count(*),coalesce(sum(length(CAST(tb.lead AS BLOB))+length(CAST(tb.provider AS BLOB))),0) FROM team_budgets tb JOIN sessions s ON s.id=tb.lead AND s.removed_at IS NULL`,
	}
	var total int64
	for _, query := range checks {
		var count, size int64
		if err = tx.QueryRowContext(ctx, query).Scan(&count, &size); err != nil {
			return out, err
		}
		if count > 2000 || size > 16<<20-total {
			return out, ErrPreparationMetadataLimit
		}
		total += size
	}
	remitRows, err := tx.QueryContext(ctx, `SELECT r.session,r.remit FROM team_role_remits r JOIN sessions s ON s.id=r.session AND s.removed_at IS NULL WHERE NOT EXISTS (SELECT 1 FROM team_members tm JOIN sessions parent ON parent.id=tm.lead AND parent.removed_at IS NULL WHERE tm.member=r.session) ORDER BY r.session`)
	if err != nil {
		return out, err
	}
	for remitRows.Next() {
		var r TemplatePreparationRoleRemit
		if err = remitRows.Scan(&r.Session, &r.Remit); err != nil {
			remitRows.Close()
			return out, err
		}
		out.RoleRemits = append(out.RoleRemits, r)
	}
	remitRows.Close()
	if err = remitRows.Err(); err != nil {
		return out, err
	}
	rows, err := tx.QueryContext(ctx, sessionSelect+` WHERE s.removed_at IS NULL ORDER BY s.id`)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		v, e := scanSession(rows)
		if e != nil {
			rows.Close()
			return out, e
		}
		out.Sessions = append(out.Sessions, v)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return out, err
	}
	rows, err = tx.QueryContext(ctx, `SELECT tm.member,tm.lead,tm.since,tm.retired,coalesce((SELECT remit FROM team_role_remits WHERE session=tm.member),tm.remit) FROM team_members tm JOIN sessions m ON m.id=tm.member AND m.removed_at IS NULL JOIN sessions l ON l.id=tm.lead AND l.removed_at IS NULL ORDER BY tm.member`)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var v TeamMember
		if err = rows.Scan(&v.Session, &v.Lead, &v.Since, &v.Retired, &v.Remit); err != nil {
			rows.Close()
			return out, err
		}
		out.Members = append(out.Members, v)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return out, err
	}
	rows, err = tx.QueryContext(ctx, `SELECT name,title,lead,turn_budget FROM rooms ORDER BY name`)
	if err != nil {
		return out, err
	}
	positions := map[string]int{}
	for rows.Next() {
		var v Room
		if err = rows.Scan(&v.Name, &v.Title, &v.Lead, &v.Budget); err != nil {
			rows.Close()
			return out, err
		}
		v.Title = groupTitle(v.Name, v.Title)
		v.Members = []RoomMember{}
		positions[v.Name] = len(out.Rooms)
		out.Rooms = append(out.Rooms, v)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return out, err
	}
	rows, err = tx.QueryContext(ctx, `SELECT rm.room,rm.member_kind,rm.member FROM room_members rm LEFT JOIN sessions s ON rm.member_kind='session' AND s.id=rm.member WHERE rm.member_kind='human' OR (s.id IS NOT NULL AND s.removed_at IS NULL) ORDER BY rm.room,rm.member`)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var room string
		var v RoomMember
		if err = rows.Scan(&room, &v.Kind, &v.Key); err != nil {
			rows.Close()
			return out, err
		}
		if i, ok := positions[room]; ok {
			out.Rooms[i].Members = append(out.Rooms[i].Members, v)
		}
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return out, err
	}
	rows, err = tx.QueryContext(ctx, `SELECT tb.lead,tb.provider,tb.allowance FROM team_budgets tb JOIN sessions s ON s.id=tb.lead AND s.removed_at IS NULL ORDER BY tb.lead,tb.provider`)
	if err != nil {
		return out, err
	}
	out.Allowances = []TemplatePreparationAllowance{}
	for rows.Next() {
		var value TemplatePreparationAllowance
		if err = rows.Scan(&value.Lead, &value.Provider, &value.Allowance); err != nil {
			rows.Close()
			return out, err
		}
		out.Allowances = append(out.Allowances, value)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return out, err
	}
	return out, tx.Commit()
}
