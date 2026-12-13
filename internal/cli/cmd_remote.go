package cli

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/chenhg5/agent2human/internal/port"
)

func localRemoteCommand(name string) bool {
	return name == "version" || name == "schema" || name == "help" || name == "self-update" || strings.HasPrefix(name, "remote ") || name == "serve" || strings.HasPrefix(name, "skills ") || strings.HasPrefix(name, "ui")
}
func requireRemote(ctx *Context) (port.Remote, error) {
	if ctx.App.Remote == nil {
		return nil, &Error{Code: "remote_unavailable", Message: "remote transport unavailable / 远程连接不可用", Suggestion: "use the a2h executable / 请使用 a2h 程序", Exit: ExitError}
	}
	return ctx.App.Remote, nil
}
func serverOnly(ctx *Context) error {
	r, e := requireRemote(ctx)
	if e != nil {
		return e
	}
	if r.Configured() {
		return &Error{Code: "remote_server_only", Message: "run this command on the server / 此命令须在服务器上运行", Suggestion: "disconnect here or run on the hub / 请断开本机连接或到服务器执行", Exit: ExitUsage}
	}
	return nil
}
func (a *App) migrateRemote() error {
	home, e := a.Home()
	if e != nil {
		return e
	}
	db := filepath.Join(home, "a2h.db")
	if _, e = os.Stat(db); e != nil {
		return &Error{Code: "not_initialized", Message: "a2h server is not initialized / a2h 服务器尚未初始化", Suggestion: "run a2h init on the server first / 请先在服务器运行 a2h init", Exit: ExitUsage}
	}
	s, e := a.Stores.Open(db)
	if e != nil {
		return e
	}
	defer s.Close()
	unlock, e := s.LockUpgrade(context.Background())
	if e != nil {
		return e
	}
	defer unlock()
	_, e = s.Migrate(context.Background())
	return e
}
func serveCommand() *Command {
	return &Command{Name: "serve", Summary: "Serve encrypted remote CLI requests / 启动加密远程服务", Examples: []Example{{"a2h serve", "listen on 127.0.0.1:8765 behind a reverse proxy"}, {"a2h serve --listen 0.0.0.0:8765 --allow-remote --tls-cert cert.pem --tls-key key.pem", "explicit network listener with TLS"}}, Flags: []Flag{{Name: "listen", Type: FlagString, Default: "127.0.0.1:8765", Description: "Listening address and port; default loopback / 监听地址，默认仅本机"}, {Name: "allow-remote", Type: FlagBool, Description: "Explicitly allow a non-loopback listener / 明确允许非本机监听"}, {Name: "tls-cert", Type: FlagString, Description: "TLS certificate file / TLS 证书文件"}, {Name: "tls-key", Type: FlagString, Sensitive: true, Description: "TLS private key file / TLS 私钥文件"}}, ExitCodes: []int{ExitOK, ExitError, ExitUsage}, Output: "serves until interrupted; GET /healthz returns only {ok:true}", Run: func(c *Context) (any, error) {
		if e := serverOnly(c); e != nil {
			return nil, e
		}
		if e := c.App.migrateRemote(); e != nil {
			return nil, e
		}
		r, _ := requireRemote(c)
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if e := r.Serve(ctx, c.String("listen"), c.Bool("allow-remote"), c.String("tls-cert"), c.String("tls-key")); e != nil {
			if strings.Contains(e.Error(), "requires --allow-remote") || strings.Contains(e.Error(), "must be given together") {
				return nil, usageError("invalid_remote_listen", "check --listen, --allow-remote and the TLS pair / 请检查监听地址、非本机许可与 TLS 参数", "%s", e)
			}
			return nil, Internal(e, "check the listen address and TLS files / 请检查监听地址与 TLS 文件")
		}
		return Raw(nil), nil
	}}
}
func remoteCommands() []*Command {
	return append(remoteInviteCommands(), []*Command{
		{Name: "remote token create", Summary: "Create a 15-minute pairing code / 创建 15 分钟有效的配对码", Examples: []Example{{"a2h remote token create --name laptop --url https://a2h.example.com", "pair a laptop"}, {"a2h remote token create --name sandbox --url https://a2h.example.com", "pair a cloud sandbox"}}, Flags: []Flag{{Name: "name", Type: FlagString, Required: true, Description: "Unique machine name / 唯一设备名"}, {Name: "url", Type: FlagString, Sensitive: true, Description: "Public HTTP(S) URL with optional path; default local HTTP / 公网 HTTP(S) 地址，可含路径，默认本机 HTTP"}}, Mutates: true, ExitCodes: []int{ExitOK, ExitUsage, ExitError, ExitDryRun}, Output: "{pairing_code, expires_in_seconds}; shown once", Run: func(c *Context) (any, error) {
			if e := serverOnly(c); e != nil {
				return nil, e
			}
			if c.DryRun {
				return &DryRun{DryRun: true, Command: c.Command.Name}, nil
			}
			if e := c.App.migrateRemote(); e != nil {
				return nil, e
			}
			r, _ := requireRemote(c)
			code, e := r.CreateToken(context.Background(), c.String("name"), c.String("url"))
			if e != nil {
				var rf *port.RemoteFault
				if errors.As(e, &rf) {
					return nil, e
				}
				return nil, Internal(e, "check the name and server database")
			}
			return struct {
				PairingCode      string `json:"pairing_code"`
				ExpiresInSeconds int    `json:"expires_in_seconds"`
			}{code, 900}, nil
		}},
		{Name: "remote token list", Summary: "List paired machines and pending tokens / 列出已配对设备与待用令牌", Examples: []Example{{"a2h remote token list", "inspect clients"}, {"a2h remote token list --format text", "human-readable list"}}, ExitCodes: []int{ExitOK, ExitError}, Output: "[{name,expires_at,paired,revoked}]", Run: func(c *Context) (any, error) {
			if e := serverOnly(c); e != nil {
				return nil, e
			}
			if e := c.App.migrateRemote(); e != nil {
				return nil, e
			}
			r, _ := requireRemote(c)
			return r.ListTokens(context.Background())
		}},
		{Name: "remote token revoke", Summary: "Revoke a paired machine immediately / 立即撤销设备授权", Examples: []Example{{"a2h remote token revoke --name laptop", "revoke a laptop"}, {"a2h remote token list", "verify revocation"}}, Flags: []Flag{{Name: "name", Type: FlagString, Required: true, Description: "Machine to revoke / 要撤销的设备"}}, Mutates: true, ExitCodes: []int{ExitOK, ExitNotFound, ExitDryRun}, Output: "{revoked, name}", Run: func(c *Context) (any, error) {
			if e := serverOnly(c); e != nil {
				return nil, e
			}
			if c.DryRun {
				return &DryRun{DryRun: true, Command: c.Command.Name}, nil
			}
			if e := c.App.migrateRemote(); e != nil {
				return nil, e
			}
			r, _ := requireRemote(c)
			if e := r.RevokeToken(context.Background(), c.String("name")); e != nil {
				if errors.Is(e, sql.ErrNoRows) {
					return nil, NotFound("remote_client_not_found", "list tokens first / 请先列出令牌", "client not found / 未找到客户端")
				}
				return nil, Internal(e, "list paired machines")
			}
			return map[string]any{"revoked": true, "name": c.String("name")}, nil
		}},
		{Name: "remote connect", Summary: "Pair this machine with an a2h server / 将本机与服务器配对", Examples: []Example{{"a2h remote connect --pair <code>", "save a private remote.json"}, {"a2h remote connect --pair <code> --ca-file proxy-ca.pem", "trust an intercepting HTTPS proxy CA"}}, Flags: []Flag{{Name: "pair", Type: FlagString, Required: true, Sensitive: true, Description: "One-time pairing code / 一次性配对码"}, {Name: "ca-file", Type: FlagString, Description: "Custom HTTPS proxy CA certificate path / 代理 CA 证书路径"}}, Mutates: true, ExitCodes: []int{ExitOK, ExitUsage, ExitError, ExitDryRun, ExitRemoteUnreachable, ExitRemoteBadServerKey}, Output: "{url,server_key_fingerprint,client_name,client_version,server_version,reachable}", Run: func(c *Context) (any, error) {
			r, e := requireRemote(c)
			if e != nil {
				return nil, e
			}
			if r.Configured() {
				return nil, Conflict("already_connected", "run a2h remote disconnect first / 请先运行 a2h remote disconnect", "already connected / 已连接")
			}
			if c.DryRun {
				return &DryRun{DryRun: true, Command: c.Command.Name}, nil
			}
			return r.Connect(context.Background(), c.String("pair"), c.String("ca-file"))
		}},
		{Name: "remote disconnect", Summary: "Return this machine to local mode / 让本机恢复本地模式", Examples: []Example{{"a2h remote disconnect", "use local a2h again"}, {"a2h remote status", "check current mode"}}, Mutates: true, ExitCodes: []int{ExitOK, ExitError, ExitDryRun}, Output: "{disconnected}", Run: func(c *Context) (any, error) {
			r, e := requireRemote(c)
			if e != nil {
				return nil, e
			}
			if c.DryRun {
				return &DryRun{DryRun: true, Command: c.Command.Name}, nil
			}
			if e := r.Disconnect(); e != nil {
				return nil, Internal(e, "check remote.json permissions")
			}
			return map[string]any{"disconnected": true}, nil
		}},
		{Name: "remote status", Summary: "Show hub, versions, key and reachability / 查看服务器、版本、密钥与连接状态", Examples: []Example{{"a2h remote status", "check connectivity"}, {"a2h remote status --format text", "human-readable status"}}, ExitCodes: []int{ExitOK, ExitRemoteUnreachable, ExitRemoteUnauthorized, ExitRemoteBadServerKey, ExitRemoteVersionMismatch}, Output: "{url,server_key_fingerprint,client_name,client_version,server_version,reachable}", Run: func(c *Context) (any, error) {
			r, e := requireRemote(c)
			if e != nil {
				return nil, e
			}
			if !r.Configured() {
				return map[string]any{"connected": false}, nil
			}
			status, err := r.Status(context.Background())
			if err != nil {
				failure := toCLIError(err)
				failure.Details = status
				return nil, failure
			}
			return status, nil
		}},
	}...)
}
