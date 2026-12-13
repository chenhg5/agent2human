package remote

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/chenhg5/agent2human/internal/port"
)

const remoteOutput = "@a2h-output@"

// allowedCommands is deliberately enumerated. Add new commands only after
// checking that they touch store data, not server-local files or processes.
const allowedCommands = `approval approve|approval get|approval list|approval reject|approval request|approval wait|attribute define|attribute list|attribute remove|backup create|brief get|contact account remove|contact account set|contact add|contact delete|contact familiarity suggest|contact find|contact get|contact link|contact list|contact merge|contact reach|contact rules|contact unlink|contact update|digest|disclosure check|draft check|draft judge|draft render|format add|format copy|format list|format preview|format remove|format show|format update|group account remove|group account set|group add|group get|group list|group member add|group member remove|group remove|group update|judge clear|judge eval|judge show|judge test|knob set|memory add|memory confirm|memory dismiss|memory done|memory kind add|memory kind list|memory kind remove|memory kind update|memory list|memory propose|memory remove|memory update|message inbound-text|message log add|message log get|message log list|message log prune|message outcome list|message outcome set|pack add|pack attach|pack detach|pack list|pack remove|pack show|pack update|platform list|policy apply|policy export|policy history|policy validate|review configure|review confirm|review proposals|review rate|review ratings|review set|review show|review stats|role get|role list|rule add|rule get|rule list|rule off|rule on|rule remove|rule restore|rule scope|rule update|sensitivity add|sensitivity list|sensitivity remove|sensitivity update|setup answer|setup apply|setup confirm|setup import|setup reset|setup review|setup schema|setup sources|setup status|style example add|style example remove|style show|tag add|tag list|tag remove|tag update|voice correct|voice list|voice remove|voice suggest|voice update`

// These commands load a policy or setup state, change it, then save a whole
// replacement. SQLite serializes each statement, but that alone cannot stop
// two CLI processes from saving snapshots based on the same old state.
// Keep this lock around only the short command execution, never a wait.
const snapshotWrites = `attribute define|attribute remove|contact account remove|contact account set|contact add|contact delete|contact link|contact merge|contact unlink|contact update|format add|format copy|format remove|format update|group account remove|group account set|group add|group member add|group member remove|group remove|group update|knob set|pack add|pack attach|pack detach|pack remove|pack update|policy apply|review confirm|rule add|rule off|rule on|rule remove|rule restore|rule update|sensitivity add|sensitivity remove|sensitivity update|setup answer|setup apply|setup confirm|setup import|setup reset|style example add|style example remove|tag add|tag remove|tag update|voice correct|voice remove|voice update`

func snapshotWrite(name string) bool { return strings.Contains("|"+snapshotWrites+"|", "|"+name+"|") }

func commandName(args []string) string {
	var words []string
	for _, a := range args {
		if strings.HasPrefix(a, "-") {
			break
		}
		words = append(words, a)
	}
	for n := len(words); n > 0; n-- {
		s := strings.Join(words[:n], " ")
		if strings.Contains("|"+allowedCommands+"|", "|"+s+"|") {
			return s
		}
	}
	return ""
}
func (m *Manager) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"ok":true}`)
	})
	mux.HandleFunc("POST /remote/pair", m.handlePair)
	mux.HandleFunc("POST /remote/rpc", m.handleRPC)
	return mux
}
func readBody(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	b, e := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
	if e != nil || len(b) > maxBody {
		w.WriteHeader(http.StatusRequestEntityTooLarge)
		return nil, false
	}
	return b, true
}
func (m *Manager) handlePair(w http.ResponseWriter, r *http.Request) {
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	pub, priv, e := readOrCreateServerKey(m.Home)
	if e != nil {
		w.WriteHeader(500)
		return
	}
	var p pairRequest
	if openAnonymous(body, pub, priv, &p) != nil {
		w.WriteHeader(400)
		return
	}
	clientRaw, e := decoded(p.ClientKey)
	if e != nil {
		w.WriteHeader(400)
		return
	}
	client, e := keyBytes(clientRaw)
	if e != nil {
		w.WriteHeader(400)
		return
	}
	if p.Version != protocol {
		reply, err := seal(pairResponse{Version: protocol, ServerVersion: m.Version}, client, pub, priv)
		if err != nil {
			w.WriteHeader(500)
			return
		}
		w.WriteHeader(http.StatusUpgradeRequired)
		w.Write(reply)
		return
	}
	ack := pairResponse{Version: protocol, ServerVersion: m.Version}
	if p.Invite {
		ack.ClientName = inviteClientName(p.Name, clientRaw)
		e = m.registerInvite(r.Context(), p.Name, p.Secret, clientRaw)
	} else {
		e = m.register(r.Context(), p.Name, p.Secret, clientRaw)
	}
	if e != nil {
		w.WriteHeader(401)
		return
	}
	reply, e := seal(ack, client, pub, priv)
	if e != nil {
		w.WriteHeader(500)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Write(reply)
}
func (m *Manager) handleRPC(w http.ResponseWriter, r *http.Request) {
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	pub, priv, e := readOrCreateServerKey(m.Home)
	if e != nil {
		w.WriteHeader(500)
		return
	}
	sender, plain, e := open(body, pub, priv)
	if e != nil {
		w.WriteHeader(400)
		return
	}
	var req request
	if json.Unmarshal(plain, &req) != nil || req.ID == "" {
		w.WriteHeader(400)
		return
	}
	client, e := m.clientKey(r.Context(), req.Name)
	if e != nil || *client != *sender {
		w.WriteHeader(401)
		return
	}
	if req.Version != protocol {
		reply, err := seal(response{Version: protocol, RequestID: req.ID, RequestHash: sha256.Sum256(body), ServerVersion: m.Version}, client, pub, priv)
		if err != nil {
			w.WriteHeader(500)
			return
		}
		w.WriteHeader(http.StatusUpgradeRequired)
		w.Write(reply)
		return
	}
	if m.consumeNonce(r.Context(), req.Name, req.ID, req.Time) != nil {
		w.WriteHeader(400)
		return
	}
	res := response{Version: protocol, RequestID: req.ID, RequestHash: sha256.Sum256(body), ServerVersion: m.Version}
	switch req.Kind {
	case "status":
		res.WorkbenchRules = m.Workbench != nil
	case "workbench":
		if req.Workbench == nil || m.Workbench == nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if req.Workbench.Method != http.MethodGet {
			m.policyMu.Lock()
			defer m.policyMu.Unlock()
		}
		out := m.Workbench(r.Context(), *req.Workbench)
		res.Workbench = &out
	case "exec":
		res.Result = m.execute(r.Context(), req)
	default:
		w.WriteHeader(400)
		return
	}
	reply, e := seal(res, client, pub, priv)
	if e != nil {
		w.WriteHeader(500)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Write(reply)
}
func (m *Manager) execute(ctx context.Context, r request) port.RemoteResult {
	denied := port.RemoteResult{Stderr: []byte(`{"error":"remote_command_denied","message":"command is not allowed over remote mode / 此命令不能远程执行","suggestion":"run this command on the hub / 请在服务器上运行","retryable":false,"input":{"argv":[]}}` + "\n"), Exit: 2}
	name := commandName(r.Args)
	if name == "" || m.Execute == nil {
		return denied
	}
	args := append([]string{}, r.Args...)
	serverPaths := map[string]string{}
	dir, e := os.MkdirTemp(m.Home, "remote-exec-")
	if e != nil {
		return denied
	}
	defer os.RemoveAll(dir)
	for i, a := range args {
		flag, val, eq := strings.Cut(a, "=")
		if !eq {
			flag = a
			if i+1 < len(args) {
				val = args[i+1]
			}
		}
		switch flag {
		case "--file", "--text-file", "--better-text-file", "--avatar":
			if val == "" {
				return denied
			}
			data, ok := r.Uploads[val]
			if !ok {
				return denied
			}
			path := filepath.Join(dir, "input-"+string(rune('a'+i)))
			if e = os.WriteFile(path, data, 0600); e != nil {
				return denied
			}
			serverPaths[path] = val
			if eq {
				args[i] = flag + "=" + path
			} else {
				args[i+1] = path
			}
		case "--output":
			if name != "backup create" {
				return denied
			}
			if eq {
				args[i] = flag + "=" + filepath.Join(dir, "backup.tar.gz")
			} else {
				args[i+1] = filepath.Join(dir, "backup.tar.gz")
			}
		}
	}
	if name == "backup create" {
		has := false
		for _, a := range args {
			if a == "--output" || strings.HasPrefix(a, "--output=") {
				has = true
			}
		}
		if !has {
			args = append(args, "--output", filepath.Join(dir, "backup.tar.gz"))
		}
	}
	result := m.executeCommand(ctx, name, args, r.Stdin)
	for path, marker := range serverPaths {
		result.Stdout = replacePath(result.Stdout, path, marker)
		result.Stderr = replacePath(result.Stderr, path, marker)
	}
	if name == "backup create" && result.Exit == 0 {
		file := filepath.Join(dir, "backup.tar.gz")
		if info, err := os.Stat(file); err != nil || info.Size() > maxFile {
			return port.RemoteResult{Stderr: []byte(`{"error":"remote_file_too_large","message":"backup exceeds the 16 MiB remote limit / 备份超过 16 MiB 远程限制","suggestion":"run backup create on the hub / 请在服务器上执行备份","retryable":false,"input":{"argv":[]}}` + "\n"), Exit: 2}
		}
		result.File, _ = os.ReadFile(file)
		result.Stdout = []byte(strings.ReplaceAll(string(result.Stdout), file, remoteOutput))
	}
	return result
}

func (m *Manager) executeCommand(ctx context.Context, name string, args []string, stdin []byte) port.RemoteResult {
	if !snapshotWrite(name) {
		return m.Execute(ctx, args, stdin)
	}
	m.policyMu.Lock()
	defer m.policyMu.Unlock()
	return m.Execute(ctx, args, stdin)
}
