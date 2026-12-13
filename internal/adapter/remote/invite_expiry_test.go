package remote

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"testing"

	"golang.org/x/crypto/nacl/box"
)

func TestInviteServerEnforcesExpiry(t *testing.T) {
	ctx := context.Background()
	hub := &Manager{Home: t.TempDir()}
	invite, code, err := hub.CreateInvite(ctx, "https://example.test/a2h", 2, 15)
	if err != nil {
		t.Fatal(err)
	}
	db, err := hub.db()
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.ExecContext(ctx, "UPDATE remote_invites SET expires_at=0 WHERE id=?", invite.ID)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	var pair pairCode
	raw, err := decoded(code)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &pair); err != nil {
		t.Fatal(err)
	}
	pub, _, err := box.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if err := hub.registerInvite(ctx, invite.ID, pair.Secret, pub[:]); err == nil {
		t.Fatal("hub registered a client after expiry")
	}
	list, err := hub.ListInvites(ctx)
	if err != nil || len(list) != 1 || list[0].Used != 0 {
		t.Fatalf("expired invite should remain unused, got %+v (%v)", list, err)
	}
}
