package remote

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/chenhg5/agent2human/internal/port"
	"golang.org/x/crypto/nacl/box"
)

func TestReplayTamperExpiryAndRevocation(t *testing.T) {
	m := &Manager{Home: t.TempDir(), Version: "test"}
	pub, _, err := readOrCreateServerKey(m.Home)
	if err != nil {
		t.Fatal(err)
	}
	code, err := m.CreateToken(context.Background(), "machine", "http://127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := decoded(code)
	var pair pairCode
	if err := json.Unmarshal(raw, &pair); err != nil {
		t.Fatal(err)
	}
	clientPub, clientPriv, err := box.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.register(context.Background(), pair.Name, pair.Secret, clientPub[:]); err != nil {
		t.Fatal(err)
	}
	if err := m.register(context.Background(), pair.Name, pair.Secret, clientPub[:]); err == nil {
		t.Fatal("pairing code reused")
	}
	req := request{Version: protocol, Name: pair.Name, ID: "fresh", Time: time.Now().Unix(), Kind: "status"}
	cipher, err := seal(req, pub, clientPub, clientPriv)
	if err != nil {
		t.Fatal(err)
	}
	send := func(body []byte) int {
		r := httptest.NewRequest(http.MethodPost, "/remote/rpc", bytes.NewReader(body))
		w := httptest.NewRecorder()
		m.Handler().ServeHTTP(w, r)
		return w.Code
	}
	if got := send(cipher); got != 200 {
		t.Fatalf("first %d", got)
	}
	restarted := &Manager{Home: m.Home, Version: m.Version}
	replayAfterRestart := httptest.NewRecorder()
	restarted.Handler().ServeHTTP(replayAfterRestart, httptest.NewRequest(http.MethodPost, "/remote/rpc", bytes.NewReader(cipher)))
	if replayAfterRestart.Code != 400 {
		t.Fatalf("replay after restart %d", replayAfterRestart.Code)
	}
	if got := send(cipher); got != 400 {
		t.Fatalf("replay %d", got)
	}
	tampered := append([]byte(nil), cipher...)
	tampered[len(tampered)-1] ^= 1
	if got := send(tampered); got != 400 {
		t.Fatalf("tamper %d", got)
	}
	expired := request{Version: protocol, Name: pair.Name, ID: "old", Time: time.Now().Add(-10 * time.Minute).Unix(), Kind: "status"}
	oldCipher, _ := seal(expired, pub, clientPub, clientPriv)
	if got := send(oldCipher); got != 400 {
		t.Fatalf("expired request %d", got)
	}
	if err := m.RevokeToken(context.Background(), pair.Name); err != nil {
		t.Fatal(err)
	}
	req.ID = "after-revoke"
	cipher, _ = seal(req, pub, clientPub, clientPriv)
	if got := send(cipher); got != 401 {
		t.Fatalf("revoked %d", got)
	}
	list, err := m.ListTokens(context.Background())
	if err != nil || len(list) != 1 || !list[0].Revoked {
		t.Fatalf("list %+v %v", list, err)
	}
	code, err = m.CreateToken(context.Background(), "expired", "http://127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ = decoded(code)
	json.Unmarshal(raw, &pair)
	db, err := m.db()
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`UPDATE remote_tokens SET expires_at=? WHERE name='expired'`, time.Now().Add(-time.Minute).Unix())
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	if err := m.register(context.Background(), "expired", pair.Secret, clientPub[:]); err == nil {
		t.Fatal("expired code accepted")
	}
}

func TestServeListenGuard(t *testing.T) {
	m := &Manager{Home: t.TempDir()}
	if err := m.Serve(context.Background(), "0.0.0.0:0", false, "", ""); err == nil {
		t.Fatal("non-loopback listener accepted without flag")
	}
	if err := m.Serve(context.Background(), "127.0.0.1:0", false, "cert.pem", ""); err == nil {
		t.Fatal("incomplete TLS pair accepted")
	}
}

func TestPairingResponseContainsNoSecret(t *testing.T) {
	m := &Manager{Home: t.TempDir(), Version: "test"}
	code, err := m.CreateToken(context.Background(), "machine", "http://127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := decoded(code)
	var pair pairCode
	json.Unmarshal(raw, &pair)
	serverRaw, _ := decoded(pair.ServerKey)
	server, _ := keyBytes(serverRaw)
	client, _, err := box.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	body, err := sealAnonymous(pairRequest{Name: pair.Name, Secret: pair.Secret, ClientKey: encoded(client[:]), Version: protocol}, server)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	m.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/remote/pair", bytes.NewReader(body)))
	if w.Code != 200 || bytes.Contains(w.Body.Bytes(), []byte(pair.Secret)) || bytes.Contains(w.Body.Bytes(), []byte(pair.Name)) {
		t.Fatalf("pair response exposes data: %d", w.Code)
	}
}

func TestResponseBoundToRequest(t *testing.T) {
	hub := &Manager{Home: t.TempDir(), Version: "hub"}
	serverPub, serverPriv, err := readOrCreateServerKey(hub.Home)
	if err != nil {
		t.Fatal(err)
	}
	clientPub, clientPriv, err := box.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/healthz" {
			w.Write([]byte(`{"ok":true}`))
			return
		}
		body, _ := io.ReadAll(r.Body)
		_, plain, err := open(body, serverPub, serverPriv)
		if err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		var req request
		json.Unmarshal(plain, &req)
		reply, err := seal(response{Version: protocol, RequestID: req.ID, RequestHash: [32]byte{}, ServerVersion: "hub"}, clientPub, serverPub, serverPriv)
		if err != nil {
			t.Error(err)
			w.WriteHeader(500)
			return
		}
		w.Write(reply)
	}))
	defer server.Close()
	client := &Manager{Home: t.TempDir(), Version: "client"}
	if err := writePrivate(client.path(), config{URL: server.URL, ServerKey: encoded(serverPub[:]), ClientPublic: encoded(clientPub[:]), ClientPrivate: encoded(clientPriv[:]), Name: "machine"}, false); err != nil {
		t.Fatal(err)
	}
	_, err = client.Status(context.Background())
	var failure *port.RemoteFault
	if !errors.As(err, &failure) || failure.Code != "remote_bad_server_key" {
		t.Fatalf("unbound response accepted: %v", err)
	}
}
