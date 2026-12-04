package foundation

// Frozen read/open gates from 1bee5d98:internal/foundation/store.go.
// Only function names and the embedded schema identifier are adapted for tests.
import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

func frozenV4CheckProfile(root string) error {
	file, err := os.Open(filepath.Join(root, MarkerName))
	if err != nil {
		return errors.Join(ErrProfileFormat, err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 1024 {
		return ErrProfileFormat
	}
	var marker struct {
		Format  string `json:"format"`
		Version int    `json:"version"`
	}
	dec := json.NewDecoder(file)
	dec.DisallowUnknownFields()
	if err = dec.Decode(&marker); err != nil {
		return ErrProfileFormat
	}
	var tail any
	if dec.Decode(&tail) != io.EOF {
		return ErrProfileFormat
	}
	if marker.Format != "dinah-foundation" || marker.Version != 4 {
		return ErrProfileFormat
	}
	return nil
}

func frozenV4Open(ctx context.Context, root string) (*Store, error) {
	if err := frozenV4CheckProfile(root); err != nil {
		return nil, err
	}
	// The driver applies documented connection pragmas to every pooled connection.
	db, err := sql.Open("sqlite", filepath.ToSlash(filepath.Join(root, "foundation.db"))+"?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=synchronous(FULL)&_pragma=busy_timeout(10000)&_pragma=cache_size(-4096)&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(4)
	fail := func(e error) (*Store, error) { db.Close(); return nil, e }
	var version int
	if err = db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return fail(err)
	}
	if version != 0 && version != 4 {
		return fail(ErrProfileFormat)
	}
	if _, err = db.ExecContext(ctx, frozenSchema4); err != nil {
		return fail(err)
	}
	for _, p := range []struct {
		query string
		want  int
	}{{"PRAGMA foreign_keys", 1}, {"PRAGMA synchronous", 2}, {"PRAGMA cache_size", -4096}} {
		var got int
		if err = db.QueryRowContext(ctx, p.query).Scan(&got); err != nil {
			return fail(err)
		}
		if got != p.want {
			return fail(fmt.Errorf("foundation setting %s = %d", p.query, got))
		}
	}
	var mode string
	if err = db.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&mode); err != nil || mode != "wal" {
		return fail(errors.Join(err, errors.New("foundation requires WAL")))
	}
	return &Store{db: db, root: root}, nil
}
