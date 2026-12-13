package cli

import (
	"path/filepath"

	"github.com/chenhg5/agent2human/internal/app"
)

// Home resolves the data directory: $A2H_HOME, else $HOME/.a2h.
func (a *App) Home() (string, error) {
	if h := a.Getenv("A2H_HOME"); h != "" {
		return filepath.Abs(h)
	}
	if h := a.Getenv("HOME"); h != "" {
		return filepath.Join(h, ".a2h"), nil
	}
	return "", &Error{Code: "no_home", Message: "neither A2H_HOME nor HOME is set",
		Suggestion: "set A2H_HOME to the directory a2h should use", Exit: ExitError}
}

// service builds the use-case service for this run's home directory.
func (a *App) service() (*app.Service, error) {
	home, err := a.Home()
	if err != nil {
		return nil, err
	}
	version, _, _ := buildVersion()
	return &app.Service{Home: home, Stores: a.Stores, Now: a.Now, Version: version, Fetch: a.Fetch, Getenv: a.Getenv,
		Releases: a.Releases, Bin: a.Bin, SkillFiles: a.Skills}, nil
}

func initCommand() *Command {
	return &Command{
		Name:    "init",
		Summary: "Create the data directory and database and load the default policy pack",
		Examples: []Example{
			{"a2h init", "set up $A2H_HOME (default ~/.a2h)"},
			{"a2h init --lang en", "English default policy"},
			{"a2h init --dry-run", "preview; exits 10, writes nothing"},
			{"a2h init --force", "delete and recreate an existing database"},
			{"A2H_HOME=/tmp/a2h-test a2h init", "use another directory"},
		},
		Flags: []Flag{
			{Name: "force", Type: FlagBool, Default: false,
				Description: "Recreate the database if it exists (deletes all data in it)"},
			{Name: "lang", Type: FlagString, Default: "zh", Enum: []string{"zh", "en"},
				Description: "Language of the default policy pack and of check messages"},
		},
		Mutates:   true,
		ExitCodes: []int{ExitOK, ExitError, ExitUsage, ExitConflict, ExitDryRun},
		Output:    "{home, database, schema_version, policy_pack, changes[]}",
		Run: func(ctx *Context) (any, error) {
			svc, err := ctx.App.service()
			if err != nil {
				return nil, err
			}
			if ctx.DryRun {
				changes, _, _, err := svc.PlanInit(ctx.Bool("force"), ctx.String("lang"))
				if err != nil {
					return nil, err
				}
				return &DryRun{DryRun: true, Command: "init", Changes: changes}, nil
			}
			return svc.Init(ctx.Bool("force"), ctx.String("lang"))
		},
	}
}
