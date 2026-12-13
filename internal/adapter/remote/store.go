package remote

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/chenhg5/agent2human/internal/port"
	_ "modernc.org/sqlite"
)

func (m *Manager) db() (*sql.DB, error) {
	path := filepath.Join(m.Home, "remote-auth.db")
	if err := os.MkdirAll(m.Home, 0700); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err = db.Exec(`CREATE TABLE IF NOT EXISTS remote_tokens (name TEXT PRIMARY KEY, secret_hash BLOB NOT NULL, expires_at INTEGER NOT NULL, used INTEGER NOT NULL DEFAULT 0);
	CREATE TABLE IF NOT EXISTS remote_clients (name TEXT PRIMARY KEY, public_key BLOB NOT NULL, revoked INTEGER NOT NULL DEFAULT 0);
	CREATE TABLE IF NOT EXISTS remote_invites (id TEXT PRIMARY KEY, secret_hash BLOB NOT NULL, expires_at INTEGER NOT NULL, max_uses INTEGER NOT NULL, used INTEGER NOT NULL DEFAULT 0, revoked INTEGER NOT NULL DEFAULT 0);
	CREATE TABLE IF NOT EXISTS remote_invite_clients (invite_id TEXT NOT NULL, client_name TEXT NOT NULL, PRIMARY KEY(invite_id,client_name));
	CREATE TABLE IF NOT EXISTS remote_nonces (client_name TEXT NOT NULL, request_id TEXT NOT NULL, created_at INTEGER NOT NULL, PRIMARY KEY(client_name, request_id));`); err != nil {
		db.Close()
		return nil, err
	}
	if err = os.Chmod(path, 0600); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}
func tokenHash(secret string) []byte { h := sha256.Sum256([]byte(secret)); return h[:] }
func normalizeServerURL(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil || strings.ContainsAny(raw, "?#") {
		return "", fault("invalid_remote_url", "invalid server URL", "use --url https://hub.example.com/a2h without credentials, query, or fragment", false)
	}
	return strings.TrimRight(u.String(), "/"), nil
}
func (m *Manager) CreateToken(ctx context.Context, name, serverURL string) (string, error) {
	if name == "" {
		return "", errors.New("machine name is required")
	}
	if serverURL == "" {
		serverURL = "http://127.0.0.1:8765"
	}
	var err error
	serverURL, err = normalizeServerURL(serverURL)
	if err != nil {
		return "", err
	}
	pub, _, e := readOrCreateServerKey(m.Home)
	if e != nil {
		return "", e
	}
	db, e := m.db()
	if e != nil {
		return "", e
	}
	defer db.Close()
	secret, e := random(32)
	if e != nil {
		return "", e
	}
	s := encoded(secret)
	expires := time.Now().Add(15 * time.Minute).Unix()
	_, e = db.ExecContext(ctx, `INSERT INTO remote_tokens(name,secret_hash,expires_at,used) VALUES(?,?,?,0) ON CONFLICT(name) DO UPDATE SET secret_hash=excluded.secret_hash,expires_at=excluded.expires_at,used=0`, name, tokenHash(s), expires)
	if e != nil {
		return "", e
	}
	code := pairCode{URL: serverURL, ServerKey: encoded(pub[:]), Name: name, Secret: s, Expires: expires}
	b, e := jsonMarshal(code)
	if e != nil {
		return "", e
	}
	return encoded(b), nil
}
func (m *Manager) ListTokens(ctx context.Context) ([]port.RemoteToken, error) {
	db, e := m.db()
	if e != nil {
		return nil, e
	}
	defer db.Close()
	rows, e := db.QueryContext(ctx, `SELECT t.name,t.expires_at,t.used,COALESCE(c.revoked,0),c.name IS NOT NULL FROM remote_tokens t LEFT JOIN remote_clients c ON c.name=t.name ORDER BY t.name`)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []port.RemoteToken{}
	for rows.Next() {
		var t port.RemoteToken
		var exp int64
		var used int
		if e = rows.Scan(&t.Name, &exp, &used, &t.Revoked, &t.Paired); e != nil {
			return nil, e
		}
		t.ExpiresAt = time.Unix(exp, 0).UTC().Format(time.RFC3339)
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	known := map[string]bool{}
	for _, t := range out {
		known[t.Name] = true
	}
	clients, err := db.QueryContext(ctx, `SELECT name, revoked FROM remote_clients ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer clients.Close()
	for clients.Next() {
		var t port.RemoteToken
		if err := clients.Scan(&t.Name, &t.Revoked); err != nil {
			return nil, err
		}
		if !known[t.Name] {
			t.Paired = true
			out = append(out, t)
		}
	}
	if err := clients.Err(); err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}
func (m *Manager) RevokeToken(ctx context.Context, name string) error {
	db, e := m.db()
	if e != nil {
		return e
	}
	defer db.Close()
	tx, e := db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	r, e := tx.ExecContext(ctx, `UPDATE remote_clients SET revoked=1 WHERE name=?`, name)
	if e != nil {
		return e
	}
	n, _ := r.RowsAffected()
	deleted, e := tx.ExecContext(ctx, `DELETE FROM remote_tokens WHERE name=?`, name)
	if e != nil {
		return e
	}
	dn, _ := deleted.RowsAffected()
	if n+dn == 0 {
		return sql.ErrNoRows
	}
	return tx.Commit()
}
func (m *Manager) register(ctx context.Context, name, secret string, pub []byte) error {
	if len(pub) != 32 {
		return errors.New("invalid client key")
	}
	db, e := m.db()
	if e != nil {
		return e
	}
	defer db.Close()
	tx, e := db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	r, e := tx.ExecContext(ctx, `UPDATE remote_tokens SET used=1 WHERE name=? AND secret_hash=? AND used=0 AND expires_at>?`, name, tokenHash(secret), time.Now().Unix())
	if e != nil {
		return e
	}
	n, _ := r.RowsAffected()
	if n != 1 {
		return errors.New("pairing code expired or already used")
	}
	_, e = tx.ExecContext(ctx, `INSERT INTO remote_clients(name,public_key,revoked) VALUES(?,?,0) ON CONFLICT(name) DO UPDATE SET public_key=excluded.public_key,revoked=0`, name, pub)
	if e != nil {
		return e
	}
	return tx.Commit()
}
func (m *Manager) clientKey(ctx context.Context, name string) (*[32]byte, error) {
	db, e := m.db()
	if e != nil {
		return nil, e
	}
	defer db.Close()
	var b []byte
	var revoked bool
	e = db.QueryRowContext(ctx, `SELECT public_key,revoked FROM remote_clients WHERE name=?`, name).Scan(&b, &revoked)
	if e != nil {
		return nil, e
	}
	if revoked {
		return nil, errors.New("revoked")
	}
	return keyBytes(b)
}
func (m *Manager) consumeNonce(ctx context.Context, name, id string, when int64) error {
	now := time.Now().Unix()
	if when < now-300 || when > now+300 {
		return errors.New("request expired")
	}
	db, e := m.db()
	if e != nil {
		return e
	}
	defer db.Close()
	_, _ = db.ExecContext(ctx, `DELETE FROM remote_nonces WHERE created_at<?`, now-600)
	_, e = db.ExecContext(ctx, `INSERT INTO remote_nonces(client_name,request_id,created_at) VALUES(?,?,?)`, name, id, now)
	if e != nil {
		return errors.New("replayed request")
	}
	return nil
}
