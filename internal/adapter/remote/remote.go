package remote

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/chenhg5/agent2human/internal/port"
	"golang.org/x/crypto/nacl/box"
)

type Manager struct {
	Home      string
	Version   string
	Execute   func(context.Context, []string, []byte) port.RemoteResult
	Client    *http.Client
	Workbench func(context.Context, port.WorkbenchRequest) port.WorkbenchResponse
	policyMu  sync.Mutex // serialize short policy read-modify-write commands on this hub
}
type config struct {
	URL           string `json:"url"`
	ServerKey     string `json:"server_key"`
	ClientPublic  string `json:"client_public"`
	ClientPrivate string `json:"client_private"`
	Name          string `json:"name"`
	CAFile        string `json:"ca_file,omitempty"`
	ServerVersion string `json:"server_version,omitempty"`
}
type pairCode struct {
	URL       string `json:"url"`
	ServerKey string `json:"server_key"`
	Name      string `json:"name"`
	Secret    string `json:"secret"`
	Expires   int64  `json:"expires"`
	Invite    bool   `json:"invite,omitempty"`
}
type pairRequest struct {
	Name      string `json:"name"`
	Secret    string `json:"secret"`
	ClientKey string `json:"client_key"`
	Invite    bool   `json:"invite,omitempty"`
	Version   int    `json:"protocol"`
}
type pairResponse struct {
	Version       int    `json:"protocol"`
	ServerVersion string `json:"server_version"`
	ClientName    string `json:"client_name,omitempty"`
}
type request struct {
	Version   int                    `json:"protocol"`
	Name      string                 `json:"name"`
	ID        string                 `json:"id"`
	Time      int64                  `json:"time"`
	Kind      string                 `json:"kind"`
	Args      []string               `json:"args,omitempty"`
	Stdin     []byte                 `json:"stdin,omitempty"`
	Workbench *port.WorkbenchRequest `json:"workbench,omitempty"`
	Uploads   map[string][]byte      `json:"uploads,omitempty"`
}
type response struct {
	Version        int                     `json:"protocol"`
	RequestID      string                  `json:"request_id"`
	RequestHash    [32]byte                `json:"request_hash"`
	Result         port.RemoteResult       `json:"result"`
	ServerVersion  string                  `json:"server_version"`
	Workbench      *port.WorkbenchResponse `json:"workbench,omitempty"`
	WorkbenchRules bool                    `json:"workbench_rules,omitempty"`
}

func jsonMarshal(v any) ([]byte, error) { return json.Marshal(v) }
func fault(code, msg, suggestion string, retry bool) error {
	translations := map[string][2]string{
		"invalid_pair_code":       {"配对码无效或已过期", "请在服务器上创建新的配对码"},
		"invalid_remote_url":      {"服务器 URL 无效", "请使用不含用户名、密码、查询参数或片段的 --url https://hub.example.com/a2h"},
		"remote_unreachable":      {"远程服务器或代理不可达", "检查网络、代理和证书后重试"},
		"remote_unauthorized":     {"客户端未授权或已被撤销", "请在服务器上重新配对"},
		"remote_bad_server_key":   {"服务器密钥或消息认证失败", "请核对服务器密钥并重新配对"},
		"remote_version_mismatch": {"客户端与服务器版本不兼容", "请更新较旧的一端"},
	}
	if zh, ok := translations[code]; ok {
		msg += " / " + zh[0]
		suggestion += " / " + zh[1]
	}
	return &port.RemoteFault{Code: code, Message: msg, Suggestion: suggestion, Retryable: retry}
}
func protocolFault(serverVersion int) error {
	update := "update a2h on the server"
	if serverVersion > protocol {
		update = "update a2h on this client"
	}
	return fault("remote_version_mismatch", fmt.Sprintf("client protocol %d, server protocol %d", protocol, serverVersion), update, false)
}
func (m *Manager) path() string     { return filepath.Join(m.Home, "remote.json") }
func (m *Manager) Configured() bool { _, e := os.Stat(m.path()); return e == nil }
func (m *Manager) readConfig() (config, error) {
	var c config
	if e := os.Chmod(m.path(), 0600); e != nil {
		return c, e
	}
	b, e := os.ReadFile(m.path())
	if e != nil {
		return c, e
	}
	e = json.Unmarshal(b, &c)
	return c, e
}
func (m *Manager) Disconnect() error {
	e := os.Remove(m.path())
	if os.IsNotExist(e) {
		return nil
	}
	return e
}
func (m *Manager) httpClient(ca string) (*http.Client, error) {
	if m.Client != nil {
		return m.Client, nil
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	if ca != "" {
		pem, e := os.ReadFile(ca)
		if e != nil {
			return nil, e
		}
		roots, e := x509.SystemCertPool()
		if e != nil {
			return nil, e
		}
		if !roots.AppendCertsFromPEM(pem) {
			return nil, errors.New("invalid CA certificate")
		}
		tr.TLSClientConfig = &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
	}
	return &http.Client{Transport: tr, Timeout: 65 * time.Minute}, nil
}
func post(ctx context.Context, cl *http.Client, url string, body []byte) ([]byte, int, error) {
	req, e := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if e != nil {
		return nil, 0, e
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	resp, e := cl.Do(req)
	if e != nil {
		return nil, 0, e
	}
	defer resp.Body.Close()
	b, e := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if e != nil {
		return nil, 0, e
	}
	if len(b) > maxBody {
		return nil, 0, errors.New("remote response too large")
	}
	return b, resp.StatusCode, nil
}
func (m *Manager) Connect(ctx context.Context, code, ca string) (port.RemoteStatus, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if ca != "" {
		absolute, err := filepath.Abs(ca)
		if err != nil {
			return port.RemoteStatus{}, err
		}
		ca = absolute
	}
	var p pairCode
	b, e := decoded(code)
	if e != nil || json.Unmarshal(b, &p) != nil {
		return port.RemoteStatus{}, fault("invalid_pair_code", "invalid pairing code", "create a new code on the hub", false)
	}
	p.URL, e = normalizeServerURL(p.URL)
	if e != nil {
		return port.RemoteStatus{}, fault("invalid_pair_code", "invalid server URL", "create a new code with --url https://hub.example.com/a2h", false)
	}
	server, e := decoded(p.ServerKey)
	if e != nil {
		return port.RemoteStatus{}, fault("invalid_pair_code", "invalid server key", "create a new code on the hub", false)
	}
	serverKey, e := keyBytes(server)
	if e != nil {
		return port.RemoteStatus{}, e
	}

	if m.Configured() {
		return m.pairedStatus(ctx, p)
	}
	if p.Expires <= time.Now().Unix() {
		return port.RemoteStatus{}, fault("invalid_pair_code", "pairing code expired", "create a new code on the hub", false)
	}
	var pub, priv *[32]byte
	var pending string
	if p.Invite {
		pending = filepath.Join(m.Home, fmt.Sprintf("remote-pending-%x.key", sha256.Sum256(b)))
		pub, priv, e = readOrCreateKey(pending)
	} else {
		pub, priv, e = box.GenerateKey(rand.Reader)
	}
	if e != nil {
		return port.RemoteStatus{}, e
	}
	if m.Configured() {
		if pending != "" {
			_ = os.Remove(pending)
		}
		return m.pairedStatus(ctx, p)
	}
	body, e := sealAnonymous(pairRequest{Name: p.Name, Secret: p.Secret, ClientKey: encoded(pub[:]), Version: protocol, Invite: p.Invite}, serverKey)
	if e != nil {
		return port.RemoteStatus{}, e
	}
	cl, e := m.httpClient(ca)
	if e != nil {
		return port.RemoteStatus{}, fault("remote_unreachable", e.Error(), "check the proxy CA file", false)
	}
	reply, status, e := post(ctx, cl, strings.TrimRight(p.URL, "/")+"/remote/pair", body)
	if e != nil {
		return port.RemoteStatus{}, fault("remote_unreachable", e.Error(), "check the server URL, proxy and CA certificate, then retry", true)
	}
	if status == http.StatusNotFound {
		return port.RemoteStatus{}, fault("remote_version_mismatch", "server does not support remote mode", "update a2h on the server", false)
	}
	if status == http.StatusBadRequest {
		return port.RemoteStatus{}, fault("remote_bad_server_key", "server could not decrypt the pairing request", "verify the server key and create a fresh pairing code", false)
	}
	if status != http.StatusOK && status != http.StatusUpgradeRequired {
		return port.RemoteStatus{}, fault("remote_unauthorized", "pairing code rejected", "create a fresh pairing code on the server", false)
	}
	sender, plain, e := open(reply, pub, priv)
	if e != nil || *sender != *serverKey {
		return port.RemoteStatus{}, fault("remote_bad_server_key", "server key did not match pairing code", "verify the hub address and create a fresh pairing code", false)
	}
	var ack pairResponse
	if json.Unmarshal(plain, &ack) != nil {
		return port.RemoteStatus{}, fault("remote_bad_server_key", "invalid signed pairing response", "verify the hub and pair again", false)
	}
	if ack.Version != protocol || status == http.StatusUpgradeRequired {
		return port.RemoteStatus{}, protocolFault(ack.Version)
	}
	c := config{URL: p.URL, ServerKey: p.ServerKey, ClientPublic: encoded(pub[:]), ClientPrivate: encoded(priv[:]), Name: p.Name, CAFile: ca, ServerVersion: ack.ServerVersion}
	if p.Invite {
		c.Name = inviteClientName(p.Name, pub[:])
		if ack.ClientName != c.Name {
			return port.RemoteStatus{}, fault("remote_version_mismatch", "hub did not confirm an invitation client", "update a2h on the hub", false)
		}
	}
	if e = writePrivate(m.path(), c, !p.Invite); os.IsExist(e) {
		return m.pairedStatus(ctx, p)
	} else if e != nil {
		return port.RemoteStatus{}, e
	}
	if pending != "" {
		_ = os.Remove(pending)
	}
	return port.RemoteStatus{URL: c.URL, ServerFingerprint: fingerprint(server), ClientName: c.Name, ClientVersion: m.Version, ServerVersion: ack.ServerVersion, Reachable: true}, nil
}
func (m *Manager) pairedStatus(ctx context.Context, p pairCode) (port.RemoteStatus, error) {
	if p.Invite {
		current, err := m.readConfig()
		if err != nil {
			return port.RemoteStatus{}, err
		}
		if current.URL == p.URL && current.ServerKey == p.ServerKey {
			return m.Status(ctx)
		}
	}
	return port.RemoteStatus{}, fault("already_connected", "already paired", "keep the current hub or disconnect explicitly first", false)
}

func (m *Manager) Status(ctx context.Context) (port.RemoteStatus, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	c, e := m.readConfig()
	if e != nil {
		return port.RemoteStatus{}, e
	}
	pub, _ := decoded(c.ServerKey)
	s := port.RemoteStatus{URL: c.URL, ServerFingerprint: fingerprint(pub), ClientName: c.Name, ClientVersion: m.Version, ServerVersion: c.ServerVersion}
	cl, e := m.httpClient(c.CAFile)
	if e != nil {
		return s, fault("remote_unreachable", e.Error(), "check the proxy CA file", false)
	}
	health, e := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(c.URL, "/")+"/healthz", nil)
	if e != nil {
		return s, fault("remote_unreachable", e.Error(), "check the hub URL", false)
	}
	probe, e := cl.Do(health)
	if e != nil {
		return s, fault("remote_unreachable", e.Error(), "check the hub, proxy and network, then retry", true)
	}
	probe.Body.Close()
	if probe.StatusCode == http.StatusNotFound {
		return s, fault("remote_version_mismatch", "server does not support remote mode", "update a2h on the server", false)
	}
	if probe.StatusCode != http.StatusOK {
		return s, fault("remote_unreachable", fmt.Sprintf("health endpoint returned HTTP %d", probe.StatusCode), "check the hub proxy configuration and retry", true)
	}
	r, e := m.call(ctx, c, request{Kind: "status"})
	if e != nil {
		return s, e
	}
	s.ServerVersion = r.ServerVersion
	s.WorkbenchRules = r.WorkbenchRules
	s.Reachable = true
	return s, nil
}
func (m *Manager) Forward(ctx context.Context, args []string, stdin io.Reader) (port.RemoteResult, error) {
	c, e := m.readConfig()
	if e != nil {
		return port.RemoteResult{}, e
	}
	copyArgs, uploads, originals, input, e := prepare(args, stdin)
	if e != nil {
		return port.RemoteResult{}, e
	}
	r, e := m.call(ctx, c, request{Kind: "exec", Args: copyArgs, Uploads: uploads, Stdin: input})
	if e != nil {
		return port.RemoteResult{}, e
	}
	if len(r.Result.File) > 0 {
		path := outputPath(args)
		if path == "" {
			path = "a2h-backup-" + time.Now().UTC().Format("20060102-150405") + ".tar.gz"
		}
		f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if e != nil {
			return port.RemoteResult{}, e
		}
		_, e = f.Write(r.Result.File)
		ce := f.Close()
		if e != nil {
			return port.RemoteResult{}, e
		}
		if ce != nil {
			return port.RemoteResult{}, ce
		}
		r.Result.Stdout = replacePath(r.Result.Stdout, remoteOutput, path)
	}
	for marker, path := range originals {
		r.Result.Stdout = replacePath(r.Result.Stdout, marker, path)
		r.Result.Stderr = replacePath(r.Result.Stderr, marker, path)
	}
	return r.Result, nil
}
func (m *Manager) call(ctx context.Context, c config, r request) (response, error) {
	var empty response
	serverBytes, e := decoded(c.ServerKey)
	if e != nil {
		return empty, e
	}
	server, e := keyBytes(serverBytes)
	if e != nil {
		return empty, e
	}
	pubBytes, e := decoded(c.ClientPublic)
	if e != nil {
		return empty, e
	}
	pub, e := keyBytes(pubBytes)
	if e != nil {
		return empty, e
	}
	privBytes, e := decoded(c.ClientPrivate)
	if e != nil {
		return empty, e
	}
	priv, e := keyBytes(privBytes)
	if e != nil {
		return empty, e
	}
	id, e := random(24)
	if e != nil {
		return empty, e
	}
	r.Version = protocol
	r.ID = encoded(id)
	r.Name = c.Name
	r.Time = time.Now().Unix()
	body, e := seal(r, server, pub, priv)
	if e != nil {
		return empty, e
	}
	cl, e := m.httpClient(c.CAFile)
	if e != nil {
		return empty, fault("remote_unreachable", e.Error(), "check the proxy CA file", false)
	}
	reply, status, e := post(ctx, cl, strings.TrimRight(c.URL, "/")+"/remote/rpc", body)
	if e != nil {
		return empty, fault("remote_unreachable", e.Error(), "check the hub, proxy and network, then retry", true)
	}
	switch status {
	case http.StatusUnauthorized:
		return empty, fault("remote_unauthorized", "client revoked or unknown", "pair this machine again with a new server token", false)
	case http.StatusNotFound:
		return empty, fault("remote_version_mismatch", "server does not support remote mode", "update a2h on the server", false)
	case http.StatusBadRequest:
		return empty, fault("remote_bad_server_key", "request could not be authenticated (expired, repeated, wrong key or altered)", "verify the hub key and retry with a fresh request", false)
	case http.StatusOK, http.StatusUpgradeRequired:
	default:
		return empty, fault("remote_unreachable", fmt.Sprintf("server returned HTTP %d", status), "check server health and retry", true)
	}
	sender, plain, e := open(reply, pub, priv)
	if e != nil || *sender != *server {
		return empty, fault("remote_bad_server_key", "response authentication failed", "verify the hub key and pairing", false)
	}
	var res response
	if json.Unmarshal(plain, &res) != nil || res.RequestID != r.ID || res.RequestHash != sha256.Sum256(body) {
		return empty, fault("remote_bad_server_key", "response did not match the request", "verify the hub key and pairing", false)
	}
	if res.Version != protocol || status == http.StatusUpgradeRequired {
		return empty, protocolFault(res.Version)
	}
	return res, nil
}
func loopback(addr string) bool {
	host, _, e := net.SplitHostPort(addr)
	if e != nil {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
func (m *Manager) Serve(ctx context.Context, listen string, allowRemote bool, cert, key string) error {
	if listen == "" {
		listen = "127.0.0.1:8765"
	}
	if !loopback(listen) && !allowRemote {
		return errors.New("non-loopback listen requires --allow-remote")
	}
	if (cert == "") != (key == "") {
		return errors.New("--tls-cert and --tls-key must be given together")
	}
	_, _, e := readOrCreateServerKey(m.Home)
	if e != nil {
		return e
	}
	ln, e := net.Listen("tcp", listen)
	if e != nil {
		return e
	}
	defer ln.Close()
	srv := &http.Server{Handler: m.Handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 60 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 8192}
	go func() {
		<-ctx.Done()
		stop, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		srv.Shutdown(stop)
	}()
	if cert != "" {
		e = srv.ServeTLS(ln, cert, key)
	} else {
		e = srv.Serve(ln)
	}
	if errors.Is(e, http.ErrServerClosed) {
		return nil
	}
	return e
}
