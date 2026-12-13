package remote_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/chenhg5/agent2human/internal/adapter/remote"
	"github.com/chenhg5/agent2human/internal/adapter/sqlite"
	"github.com/chenhg5/agent2human/internal/cli"
	"github.com/chenhg5/agent2human/skills"
)

func TestBatchInviteConcurrentUseAndRevocation(t *testing.T) {
	hub, _, server, _, _ := setup(t)
	ctx := context.Background()
	invite, code, err := hub.CreateInvite(ctx, server.URL, 2, 15)
	if err != nil {
		t.Fatal(err)
	}
	managers := []*remote.Manager{
		{Home: t.TempDir()}, {Home: t.TempDir()}, {Home: t.TempDir()}, {Home: t.TempDir()},
	}
	names := make(chan string, len(managers))
	var group sync.WaitGroup
	for _, client := range managers {
		group.Go(func() {
			status, err := client.Connect(ctx, code, "")
			if err == nil {
				names <- status.ClientName
			}
		})
	}
	group.Wait()
	close(names)
	paired := map[string]bool{}
	for name := range names {
		paired[name] = true
	}
	if len(paired) != 2 {
		t.Fatalf("expected exactly two unique clients, got %d", len(paired))
	}
	list, err := hub.ListInvites(ctx)
	if err != nil || len(list) != 1 || list[0].Used != 2 {
		t.Fatalf("unexpected usage: %+v (%v)", list, err)
	}
	if err := hub.RevokeInvite(ctx, invite.ID); err != nil {
		t.Fatal(err)
	}
	for _, client := range managers {
		if client.Configured() {
			status, err := client.Connect(ctx, code, "")
			if err != nil || !paired[status.ClientName] {
				t.Fatalf("existing client lost access: %v", err)
			}
			if err := hub.RevokeToken(ctx, status.ClientName); err != nil {
				t.Fatal(err)
			}
			if _, err := client.Status(ctx); err == nil {
				t.Fatal("revoked client still has access")
			}
			break
		}
	}
	open, fresh, err := hub.CreateInvite(ctx, server.URL, 2, 15)
	if err != nil {
		t.Fatal(err)
	}
	if err := hub.RevokeInvite(ctx, open.ID); err != nil {
		t.Fatal(err)
	}
	newClient := &remote.Manager{Home: t.TempDir()}
	if _, err := newClient.Connect(ctx, fresh, ""); err == nil {
		t.Fatal("unused revoked invite accepted")
	}
}

type dropPairReply struct{}

func (dropPairReply) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	resp.Body.Close()
	return nil, io.ErrUnexpectedEOF
}

func TestInviteRetriesAfterLostReply(t *testing.T) {
	hub, _, server, _, _ := setup(t)
	ctx := context.Background()
	_, code, err := hub.CreateInvite(ctx, server.URL, 1, 15)
	if err != nil {
		t.Fatal(err)
	}
	client := &remote.Manager{Home: t.TempDir(), Client: &http.Client{Transport: dropPairReply{}}}
	if _, err := client.Connect(ctx, code, ""); err == nil || client.Configured() {
		t.Fatal("expected loss before writing client config")
	}
	client.Client = nil
	if status, err := client.Connect(ctx, code, ""); err != nil || !status.Reachable {
		t.Fatalf("retry must recover the registered slot: %v", err)
	}
	list, err := hub.ListInvites(ctx)
	if err != nil || len(list) != 1 || list[0].Used != 1 {
		t.Fatalf("unexpected usage: %+v (%v)", list, err)
	}
}

func TestRemoteJoinInstallsSkillsAndPreservesPairing(t *testing.T) {
	hub, client, server, home, clientHome := setup(t)
	_, code, err := hub.CreateInvite(context.Background(), server.URL, 2, 15)
	if err != nil {
		t.Fatal(err)
	}
	envHome := t.TempDir()
	join := func(secret string) (int, string) {
		var out, errs bytes.Buffer
		app := &cli.App{
			Stdout: &out, Stderr: &errs, Stdin: strings.NewReader(secret), Stores: sqlite.Factory{}, Remote: client, Skills: skills.FS,
			Getenv: func(key string) string {
				switch key {
				case "A2H_HOME":
					return clientHome
				case "HOME", "USERPROFILE":
					return envHome
				}
				return ""
			},
		}
		return app.Run([]string{"remote", "join", "--target", "codex"}), errs.String()
	}
	if rc, err := join(code); rc != 0 {
		t.Fatalf("join reused pairing: exit %d, %s", rc, err)
	}
	if _, err := os.Stat(filepath.Join(envHome, ".agents", "skills", "a2h-communicate", "SKILL.md")); err != nil {
		t.Fatal(err)
	}
	list, _ := hub.ListInvites(context.Background())
	if len(list) != 1 || list[0].Used != 0 {
		t.Fatal("reuse charged an invite slot")
	}
	other, _, otherServer, _, _ := setup(t)
	_, otherCode, err := other.CreateInvite(context.Background(), otherServer.URL, 1, 30)
	if err != nil {
		t.Fatal(err)
	}
	if rc, errs := join(otherCode); rc != 5 || strings.Contains(errs, otherCode) {
		t.Fatalf("join should preserve the current hub and redact invite, exit %d", rc)
	}
	rc, output, _ := run(t, home, hub, "remote", "invite", "create", "--url", server.URL, "--max-uses", "5", "--version", "v1.2.3")
	var generated struct{ Command string }
	if rc != 0 || json.Unmarshal([]byte(output), &generated) != nil || !strings.Contains(generated.Command, "/v1.2.3/scripts/remote-join.sh") {
		t.Fatalf("invite creation did not emit a pinned bootstrap command, exit %d", rc)
	}
}
