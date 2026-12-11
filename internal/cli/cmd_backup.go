package cli

import (
	"os"
	"path/filepath"

	"github.com/chenhg5/agent2human/internal/app"
)

func backupCommands() []*Command {
	return []*Command{
		{
			Name:    "backup create",
			Summary: "Back up everything (database snapshot, avatars) to one private file",
			Examples: []Example{
				{"a2h backup create", "a2h-backup-<time>.tar.gz in the current directory, owner-only"},
				{"a2h backup create --output ~/a2h-before-move.tar.gz", "to move to another computer"},
			},
			Flags:     []Flag{{Name: "output", Type: FlagString, Description: "File to write (must not exist); default a2h-backup-<time>.tar.gz here"}},
			ExitCodes: []int{ExitOK, ExitUsage, ExitNotFound, ExitConflict},
			Output:    "{file, bytes, manifest{format, a2h_version, schema_version, policy_format, created_at, counts{}, avatars, files[]}, contains}",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) { return s.CreateBackup(ctx.String("output")) })
			},
		},
		{
			Name:    "backup restore",
			Summary: "Replace all data with a backup (checked first; the current data is backed up)",
			Examples: []Example{
				{"a2h backup restore --file a2h-backup.tar.gz --dry-run", "check it and compare with the current data; exits 10"},
				{`a2h backup restore --file a2h-backup.tar.gz --yes --via chat --said "恢复昨天的备份"`, "only after the user asked for it"},
			},
			Flags: []Flag{
				{Name: "file", Type: FlagString, Required: true, Description: "A backup made by a2h backup create"},
				{Name: "yes", Type: FlagBool, Default: false, Description: "Confirm replacing everything (after the user agreed)"},
			},
			Mutates:   true,
			ExitCodes: []int{ExitOK, ExitUsage, ExitNotFound, ExitConflict, ExitDryRun},
			Output:    "{file, manifest, backup{counts}, current{counts}, changes[], migrated, auto_backup, policy_version, note}",
			Run: func(ctx *Context) (any, error) {
				name := ctx.String("file")
				f, err := os.Open(name)
				if err != nil {
					return nil, &Error{Code: "file_not_found", Message: "cannot open " + name, Suggestion: "pass the path of a backup made by a2h backup create", Exit: ExitNotFound}
				}
				defer f.Close()
				svc, err := ctx.App.service()
				if err != nil {
					return nil, err
				}
				svc.Via, svc.Said = ctx.String("via"), ctx.String("said")
				res, err := svc.RestoreBackup(f, filepath.Base(name), app.RestoreOptions{DryRun: ctx.DryRun, Confirm: ctx.Bool("yes")})
				if err != nil || !ctx.DryRun {
					return res, err
				}
				return &DryRun{DryRun: true, Command: "backup restore", Changes: res.Changes, Details: res}, nil
			},
		},
		{
			Name:      "backup list",
			Summary:   "List the automatic backups made before each restore",
			Examples:  []Example{{"a2h backup list", "newest first, with what each holds"}, {"a2h backup restore --file <file> --dry-run", "check one before going back to it"}},
			ExitCodes: []int{ExitOK},
			Output:    "[{file, bytes, created_at, manifest}]",
			Run: func(ctx *Context) (any, error) {
				svc, err := ctx.App.service()
				if err != nil {
					return nil, err
				}
				return svc.ListBackups()
			},
		},
	}
}
