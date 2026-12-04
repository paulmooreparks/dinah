package foundation

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"modernc.org/sqlite"
)

type switchCommitErrorDriver struct{}

func (switchCommitErrorDriver) Open(name string) (driver.Conn, error) {
	c, err := new(sqlite.Driver).Open(name)
	if err != nil {
		return nil, err
	}
	return switchCommitErrorConn{c}, nil
}

type switchCommitErrorConn struct{ driver.Conn }

func (c switchCommitErrorConn) Begin() (driver.Tx, error) {
	tx, err := c.Conn.Begin()
	if err != nil {
		return nil, err
	}
	return switchCommitErrorTx{tx}, nil
}

type switchCommitErrorTx struct{ driver.Tx }

func (tx switchCommitErrorTx) Commit() error {
	if err := tx.Tx.Commit(); err != nil {
		return err
	}
	return errors.New("invented commit response loss after successful publication")
}

var switchFailureDriverID atomic.Int64

func TestSwitchCommitErrorDoesNotAssumeRollbackOrSend(t *testing.T) {
	s, c, host, events := switchFixture(t)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("foundation-switch-commit-error-%d", switchFailureDriverID.Add(1))
	sql.Register(name, switchCommitErrorDriver{})
	db, err := sql.Open(name, filepath.ToSlash(filepath.Join(s.root, "foundation.db"))+"?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=synchronous(FULL)")
	if err != nil {
		t.Fatal(err)
	}
	s.db = db
	defer db.Close()
	host.Activated = func(SwitchAttachment) { t.Error("uncertain commit published an unverified runtime") }
	host.Send = func(context.Context, SwitchDelivery) (SwitchSendStatus, error) {
		t.Error("uncertain commit submitted a handoff")
		return SwitchSendUnknown, nil
	}
	result, err := s.Switch(t.Context(), SwitchRequest{ChatID: c.ID, Provider: "fixture-target"}, host)
	if !errors.Is(err, ErrSwitchActivationUnknown) {
		t.Fatal("commit response loss was not classified as unknown", err)
	}
	if result.Status != SwitchSendUnknown || result.Attachment.Chat.ID != "" {
		t.Fatal("uncertain activation claimed a committed attachment")
	}
	if _, err = os.Stat(result.ExportPath); err != nil {
		t.Fatal("possibly committed export was removed", err)
	}
	if slicesContain(*events, "discard") {
		t.Fatal("possibly active native preparation was discarded")
	}
	current, err := s.Chat(t.Context(), c.ID)
	if err != nil || current.Generation != c.Generation+1 {
		t.Fatal("fault fixture did not commit before losing its result", err)
	}
	state, err := s.SwitchOutcome(t.Context(), c.ID)
	if err != nil || state != SwitchSendUnknown {
		t.Fatal("restart could infer safe submission", err)
	}
}
