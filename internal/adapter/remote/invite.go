package remote

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/chenhg5/agent2human/internal/port"
)

func (m *Manager) CreateInvite(ctx context.Context, rawURL string, maxUses, minutes int) (port.RemoteInvite, string, error) {
	if maxUses < 1 || maxUses > 100 || minutes < 1 || minutes > 1440 {
		return port.RemoteInvite{}, "", errors.New("invite limits out of range")
	}
	serverURL, err := normalizeServerURL(rawURL)
	if err != nil {
		return port.RemoteInvite{}, "", err
	}
	pub, _, err := readOrCreateServerKey(m.Home)
	if err != nil {
		return port.RemoteInvite{}, "", err
	}
	id, err := random(12)
	if err != nil {
		return port.RemoteInvite{}, "", err
	}
	secret, err := random(32)
	if err != nil {
		return port.RemoteInvite{}, "", err
	}
	expires := time.Now().Add(time.Duration(minutes) * time.Minute).UTC().Truncate(time.Second)
	code := pairCode{URL: serverURL, ServerKey: encoded(pub[:]), Name: encoded(id), Secret: encoded(secret), Expires: expires.Unix(), Invite: true}
	raw, err := jsonMarshal(code)
	if err != nil {
		return port.RemoteInvite{}, "", err
	}
	db, err := m.db()
	if err != nil {
		return port.RemoteInvite{}, "", err
	}
	defer db.Close()
	_, err = db.ExecContext(ctx, `INSERT INTO remote_invites(id,secret_hash,expires_at,max_uses) VALUES(?,?,?,?)`, code.Name, tokenHash(code.Secret), code.Expires, maxUses)
	if err != nil {
		return port.RemoteInvite{}, "", err
	}
	return port.RemoteInvite{ID: code.Name, ExpiresAt: expires.Format(time.RFC3339), MaxUses: maxUses}, encoded(raw), nil
}

func (m *Manager) ListInvites(ctx context.Context) ([]port.RemoteInvite, error) {
	db, err := m.db()
	if err != nil {
		return nil, err
	}
	defer db.Close()
	rows, err := db.QueryContext(ctx, `SELECT id, expires_at, max_uses, used, revoked FROM remote_invites ORDER BY expires_at DESC, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	invites := []port.RemoteInvite{}
	for rows.Next() {
		var invite port.RemoteInvite
		var expires int64
		if err := rows.Scan(&invite.ID, &expires, &invite.MaxUses, &invite.Used, &invite.Revoked); err != nil {
			return nil, err
		}
		invite.ExpiresAt = time.Unix(expires, 0).UTC().Format(time.RFC3339)
		invites = append(invites, invite)
	}
	return invites, rows.Err()
}

func (m *Manager) RevokeInvite(ctx context.Context, id string) error {
	db, err := m.db()
	if err != nil {
		return err
	}
	defer db.Close()
	result, err := db.ExecContext(ctx, `UPDATE remote_invites SET revoked=1 WHERE id=?`, id)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func inviteClientName(inviteID string, pub []byte) string {
	hash := sha256.Sum256(pub)
	return fmt.Sprintf("invite-%s-%x", inviteID, hash[:12])
}

func (m *Manager) registerInvite(ctx context.Context, id, secret string, pub []byte) error {
	name := inviteClientName(id, pub)
	db, err := m.db()
	if err != nil {
		return err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// The first statement takes the write lock. Retrying with the same key does
	// not consume another slot or reactivate a client that was revoked.
	result, err := tx.ExecContext(ctx, `UPDATE remote_invites SET used=used+1
		WHERE id=? AND secret_hash=? AND expires_at>? AND revoked=0 AND used<max_uses
		AND NOT EXISTS (SELECT 1 FROM remote_invite_clients WHERE invite_id=? AND client_name=?)`, id, tokenHash(secret), time.Now().Unix(), id, name)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		var known int
		err := tx.QueryRowContext(ctx, `SELECT 1 FROM remote_invites i
			JOIN remote_invite_clients r ON r.invite_id=i.id
			JOIN remote_clients c ON c.name=r.client_name
			WHERE i.id=? AND i.secret_hash=? AND i.expires_at>? AND i.revoked=0
			AND c.name=? AND c.public_key=? AND c.revoked=0`, id, tokenHash(secret), time.Now().Unix(), name, pub).Scan(&known)
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO remote_clients(name,public_key) VALUES(?,?)`, name, pub); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO remote_invite_clients(invite_id,client_name) VALUES(?,?)`, id, name); err != nil {
		return err
	}
	return tx.Commit()
}
