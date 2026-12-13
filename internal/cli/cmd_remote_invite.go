package cli

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"

	"github.com/chenhg5/agent2human/internal/port"
)

var bootstrapReleaseVersion = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)

func remoteInviteCommands() []*Command {
	return []*Command{
		{
			Name:    "remote invite create",
			Summary: "Create one install-and-join command for multiple devices / 创建多台设备可用的一键接入命令",
			Examples: []Example{
				{"a2h remote invite create --url https://hub.example.org/a2h --max-uses 5", "invite five devices"},
				{"a2h remote invite create --url https://hub.example.org --ttl-minutes 15 --target codex", "invite a Codex device"},
			},
			Flags: []Flag{
				{Name: "url", Type: FlagString, Required: true, Sensitive: true, Description: "Public hub URL / 公开的服务器 URL"},
				{Name: "max-uses", Type: FlagInt, Default: 1, Description: "Maximum devices (1–100) / 最多接入设备数"},
				{Name: "ttl-minutes", Type: FlagInt, Default: 30, Description: "Invite validity in minutes (1–1440) / 有效分钟数"},
				{Name: "target", Type: FlagString, Default: "both", Description: "Skill target: both, codex or claude / Skill 安装目标"},
				{Name: "version", Type: FlagString, Description: "Released client tag; defaults to this build's release / 客户端发行版本"},
			},
			Mutates: true, ExitCodes: []int{ExitOK, ExitUsage, ExitError, ExitDryRun},
			Output: "{id,max_uses,used,expires_at,revoked,command}; command shown once / 命令仅显示一次",
			Run:    createRemoteInvite,
		},
		{
			Name: "remote invite list", Summary: "List invitations without codes / 查看邀请及用量",
			Examples:  []Example{{"a2h remote invite list", "list invites"}, {"a2h remote invite list --format text", "view remaining capacity"}},
			ExitCodes: []int{ExitOK, ExitUsage, ExitError}, Output: "[{id,max_uses,used,expires_at,revoked}]",
			Run: func(c *Context) (any, error) {
				if err := serverOnly(c); err != nil {
					return nil, err
				}
				r, _ := requireRemote(c)
				return r.ListInvites(context.Background())
			},
		},
		{
			Name: "remote invite revoke", Summary: "Stop an invitation from enrolling more clients / 停止邀请后续接入",
			Examples: []Example{{"a2h remote invite revoke --id example", "close an invite"}, {"a2h remote invite revoke --id example --dry-run", "preview revocation"}},
			Flags:    []Flag{{Name: "id", Type: FlagString, Required: true, Description: "Invitation ID / 邀请编号"}},
			Mutates:  true, ExitCodes: []int{ExitOK, ExitUsage, ExitError, ExitNotFound, ExitDryRun}, Output: "{id,revoked}",
			Run: func(c *Context) (any, error) {
				if err := serverOnly(c); err != nil {
					return nil, err
				}
				if c.DryRun {
					return &DryRun{DryRun: true, Command: c.Command.Name}, nil
				}
				r, _ := requireRemote(c)
				id := c.String("id")
				if err := r.RevokeInvite(context.Background(), id); err != nil {
					if errors.Is(err, sql.ErrNoRows) {
						return nil, NotFound("remote_invite_not_found", "run a2h remote invite list / 请先列出邀请", "invite not found / 未找到邀请")
					}
					return nil, err
				}
				return map[string]any{"id": id, "revoked": true}, nil
			},
		},
		{
			Name: "remote join", Summary: "Install agent skills and join a hub / 安装 Skill 并接入远程服务器",
			Examples: []Example{{"a2h remote join < code.txt", "read an invite from stdin"}, {"a2h remote join --target codex < code.txt", "install only Codex skills"}},
			Flags: []Flag{
				{Name: "target", Type: FlagString, Default: "both", Description: "Skill target: both, codex or claude / Skill 安装目标"},
				{Name: "ca-file", Type: FlagString, Description: "Custom HTTPS proxy CA certificate / 代理 CA 证书"},
			},
			Mutates: true, ExitCodes: []int{ExitOK, ExitUsage, ExitError, ExitConflict, ExitDryRun, ExitRemoteUnreachable, ExitRemoteUnauthorized, ExitRemoteBadServerKey, ExitRemoteVersionMismatch},
			Output: "{remote, skill_dirs}; reads the pairing invitation from stdin / 从标准输入读取邀请",
			Run:    joinRemote,
		},
	}
}

func remoteSkillTargets(target string) ([]string, error) {
	switch target {
	case "both":
		return []string{"codex", "claude"}, nil
	case "codex", "claude":
		return []string{target}, nil
	default:
		return nil, usageError("invalid_skill_target", "use both, codex or claude / 请选择 both、codex 或 claude", "invalid skill target / Skill 安装目标无效")
	}
}

func createRemoteInvite(c *Context) (any, error) {
	if err := serverOnly(c); err != nil {
		return nil, err
	}
	target := c.String("target")
	if _, err := remoteSkillTargets(target); err != nil {
		return nil, err
	}
	maxUses, minutes := c.Int("max-uses"), c.Int("ttl-minutes")
	if maxUses < 1 || maxUses > 100 || minutes < 1 || minutes > 1440 {
		return nil, usageError("invalid_invite_limits", "use 1–100 devices and 1–1440 minutes / 请输入有效接入次数与分钟", "invite limits out of range / 超出邀请限额")
	}
	version := c.String("version")
	if version == "" {
		version = BuildVersion()
	}
	if !bootstrapReleaseVersion.MatchString(version) {
		return nil, usageError("invalid_bootstrap_version", "use a released a2h build or pass its release tag with --version / 请使用正式版或传入发行标签", "a release tag such as v1.0.0 is required / 需要正式版本标签")
	}
	if c.DryRun {
		return &DryRun{DryRun: true, Command: c.Command.Name}, nil
	}
	if err := c.App.migrateRemote(); err != nil {
		return nil, err
	}
	r, _ := requireRemote(c)
	invite, code, err := r.CreateInvite(context.Background(), c.String("url"), maxUses, minutes)
	if err != nil {
		return nil, err
	}
	// The validated version and target contain no shell metacharacters.
	// The transport outputs the code in raw URL-safe base64.
	command := fmt.Sprintf(`(set +x; a2h_bootstrap=$(curl -fsSL 'https://raw.githubusercontent.com/chenhg5/agent2human/%s/scripts/remote-join.sh') && printf '%%s\n' '%s' | bash -c "$a2h_bootstrap" -- '%s' '%s')`, version, code, version, target)
	return struct {
		port.RemoteInvite
		Command string `json:"command"`
	}{invite, command}, nil
}

func joinRemote(c *Context) (any, error) {
	r, err := requireRemote(c)
	if err != nil {
		return nil, err
	}
	targets, err := remoteSkillTargets(c.String("target"))
	if err != nil {
		return nil, err
	}
	if c.DryRun {
		return &DryRun{DryRun: true, Command: c.Command.Name}, nil
	}
	hint := "pipe the invitation on stdin / 请从标准输入传入邀请"
	if c.App.Stdin == nil {
		return nil, usageError("missing_invite", hint, "missing invitation / 缺少邀请")
	}
	if file, ok := c.App.Stdin.(*os.File); ok {
		if info, err := file.Stat(); err == nil && info.Mode()&os.ModeCharDevice != 0 {
			return nil, usageError("missing_invite", hint, "missing invitation on stdin / 缺少邀请")
		}
	}
	raw, err := io.ReadAll(io.LimitReader(c.App.Stdin, 8193))
	if err != nil || len(raw) > 8192 || len(strings.TrimSpace(string(raw))) == 0 {
		return nil, usageError("invalid_invite_input", hint, "invalid invitation input / 邀请输入无效")
	}
	ctx := context.Background()
	if _, err = r.Connect(ctx, strings.TrimSpace(string(raw)), c.String("ca-file")); err != nil {
		return nil, err
	}
	status, err := r.Status(ctx)
	if err != nil {
		return nil, err
	}
	svc, err := c.App.service()
	if err != nil {
		return nil, err
	}
	dirs := make([]string, 0, len(targets))
	for _, target := range targets {
		skill, err := svc.InstallSkills(target, false)
		if err != nil {
			return nil, err
		}
		dirs = append(dirs, skill.Dir)
	}
	return struct {
		Remote    port.RemoteStatus `json:"remote"`
		SkillDirs []string          `json:"skill_dirs"`
	}{status, dirs}, nil
}
