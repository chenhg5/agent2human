package sqlite

import (
	"context"
	"database/sql"
	"fmt"
)

// lockSuffix names the file next to the database that serializes upgrades.
const lockSuffix = ".lock"

// upgradeLockWait is how long LockUpgrade waits for another process.
const upgradeLockWait = "120000"

// LockUpgrade serializes migrations and one-time upgrades between
// processes: it holds a write transaction on a small database next to
// the store (a2h.db.lock) until unlock is called. A second caller, in this
// process or another, waits (up to two minutes) instead of failing. The
// lock is a separate file so that the store itself stays writable by the
// holder; SQLite releases it if the process dies.
func (s *Store) LockUpgrade(ctx context.Context) (unlock func(), err error) {
	db, err := sql.Open("sqlite", "file:"+s.path+lockSuffix+"?_pragma=busy_timeout("+upgradeLockWait+")")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	conn, err := db.Conn(ctx)
	if err != nil {
		db.Close()
		return nil, err
	}
	fail := func(err error) (func(), error) {
		conn.Close()
		db.Close()
		return nil, fmt.Errorf("upgrade lock: %w", err)
	}
	if _, err := conn.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS upgrade_lock (n INTEGER)`); err != nil {
		return fail(err)
	}
	restrictPermissions(s.path)
	if _, err := conn.ExecContext(ctx, `BEGIN IMMEDIATE`); err != nil {
		return fail(err)
	}
	if _, err := conn.ExecContext(ctx, `INSERT INTO upgrade_lock(n) VALUES (1)`); err != nil {
		conn.ExecContext(context.Background(), `ROLLBACK`)
		return fail(err)
	}
	return func() {
		conn.ExecContext(context.Background(), `ROLLBACK`)
		conn.Close()
		db.Close()
	}, nil
}
