package app

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"

	"github.com/chenhg5/agent2human/internal/update"
)

// SkillsFile records, in the home, the directories a2h skills install put
// skills in, so self-update and a2h skills update can refresh them.
const SkillsFile = "skills.json"

type skillsRecord struct {
	Dirs []string `json:"dirs"`
}

func (s *Service) skillDirs() []string {
	var r skillsRecord
	if b, err := os.ReadFile(filepath.Join(s.Home, SkillsFile)); err == nil {
		json.Unmarshal(b, &r)
	}
	return r.Dirs
}

func (s *Service) recordSkillDir(dir string) error {
	dirs := s.skillDirs()
	for _, d := range dirs {
		if d == dir {
			return nil
		}
	}
	dirs = append(dirs, dir)
	sort.Strings(dirs)
	if err := os.MkdirAll(s.Home, 0o700); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(skillsRecord{Dirs: dirs}, "", "  ")
	return writeAtomic(filepath.Join(s.Home, SkillsFile), b, 0o600)
}

// userHome is the user's home directory ($HOME, %USERPROFILE%).
func (s *Service) userHome() (string, error) {
	if s.Getenv != nil {
		for _, k := range []string{"HOME", "USERPROFILE"} {
			if h := s.Getenv(k); h != "" {
				return h, nil
			}
		}
	}
	return os.UserHomeDir()
}

// SkillTargets are the named install targets: where each agent loads
// skills for the local user.
var SkillTargets = map[string]string{
	"claude": filepath.Join(".claude", "skills"), // Claude Code
	"codex":  filepath.Join(".agents", "skills"), // Codex
	"agents": filepath.Join(".agents", "skills"),
}

func (s *Service) skillTarget(target string) (string, error) {
	if target == "" {
		return "", Invalid("missing_target", "pass --target claude, codex, agents or a directory", "no target given")
	}
	if rel, ok := SkillTargets[target]; ok {
		home, err := s.userHome()
		if err != nil {
			return "", Internal(err, "pass a directory as --target")
		}
		return filepath.Join(home, rel), nil
	}
	dir, err := filepath.Abs(target)
	if err != nil {
		return "", Invalid("invalid_target", "pass claude, codex, agents or a directory", "%v", err)
	}
	return dir, nil
}

// builtinSkills are the skill files built into this binary.
func (s *Service) builtinSkills() (map[string][]byte, error) {
	if s.SkillFiles == nil {
		return nil, Invalid("skills_unavailable", "copy skills/ from a release package by hand", "this a2h build has no skills built in")
	}
	out := map[string][]byte{}
	for _, name := range update.SkillNames {
		err := fs.WalkDir(s.SkillFiles, name, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			b, err := fs.ReadFile(s.SkillFiles, p)
			out[p] = b
			return err
		})
		if err != nil {
			return nil, Internal(err, "")
		}
	}
	return out, nil
}

// writeSkills replaces a2h's own skill folders in dir with files (paths
// like "a2h-setup/SKILL.md"); other folders in dir are not touched. Each
// folder is written beside the old one and swapped in.
func writeSkills(dir string, files map[string][]byte) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, name := range update.SkillNames {
		tmp, err := os.MkdirTemp(dir, "."+name+".a2h-")
		if err != nil {
			return err
		}
		n := 0
		for p, b := range files {
			rest, ok := cutDir(p, name)
			if !ok {
				continue
			}
			dst := filepath.Join(tmp, filepath.FromSlash(rest))
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				os.RemoveAll(tmp)
				return err
			}
			if err := os.WriteFile(dst, b, 0o644); err != nil {
				os.RemoveAll(tmp)
				return err
			}
			n++
		}
		if n == 0 {
			os.RemoveAll(tmp)
			continue
		}
		os.Chmod(tmp, 0o755)
		target := filepath.Join(dir, name)
		if err := os.RemoveAll(target); err != nil {
			os.RemoveAll(tmp)
			return err
		}
		if err := os.Rename(tmp, target); err != nil {
			os.RemoveAll(tmp)
			return err
		}
	}
	return nil
}

func cutDir(p, name string) (string, bool) {
	p = path.Clean(p)
	if len(p) <= len(name)+1 || p[:len(name)+1] != name+"/" {
		return "", false
	}
	return p[len(name)+1:], true
}

// SkillsInstallResult is the outcome of a2h skills install.
type SkillsInstallResult struct {
	Dir      string   `json:"dir"`
	Skills   []string `json:"skills"`
	Files    int      `json:"files"`
	Recorded bool     `json:"recorded"`
	DryRun   bool     `json:"dry_run,omitempty"`
}

// InstallSkills copies the built-in skills into target (claude, codex,
// agents or a directory) and records the directory for later updates.
func (s *Service) InstallSkills(target string, dryRun bool) (*SkillsInstallResult, error) {
	dir, err := s.skillTarget(target)
	if err != nil {
		return nil, err
	}
	files, err := s.builtinSkills()
	if err != nil {
		return nil, err
	}
	res := &SkillsInstallResult{Dir: dir, Skills: update.SkillNames, Files: len(files), DryRun: dryRun}
	if dryRun {
		return res, nil
	}
	if err := writeSkills(dir, files); err != nil {
		return nil, Internal(err, "check that you can write to "+dir)
	}
	if err := s.recordSkillDir(dir); err != nil {
		return nil, Internal(err, "the skills are installed but a2h could not record where; check $A2H_HOME")
	}
	res.Recorded = true
	return res, nil
}

// SkillsUpdateResult is the outcome of a2h skills update.
type SkillsUpdateResult struct {
	Updated []string `json:"updated"`
	Missing []string `json:"missing"` // recorded directories that are gone
	Failed  []string `json:"failed,omitempty"`
	DryRun  bool     `json:"dry_run,omitempty"`
}

// UpdateSkills copies the built-in skills into every recorded directory.
func (s *Service) UpdateSkills(dryRun bool) (*SkillsUpdateResult, error) {
	files, err := s.builtinSkills()
	if err != nil {
		return nil, err
	}
	res := &SkillsUpdateResult{Updated: []string{}, Missing: []string{}, DryRun: dryRun}
	for _, d := range s.skillDirs() {
		if fi, err := os.Stat(d); err != nil || !fi.IsDir() {
			res.Missing = append(res.Missing, d)
			continue
		}
		if !dryRun {
			if err := writeSkills(d, files); err != nil {
				res.Failed = append(res.Failed, d)
				continue
			}
		}
		res.Updated = append(res.Updated, d)
	}
	return res, nil
}

// SkillDir is one recorded skills directory.
type SkillDir struct {
	Dir       string `json:"dir"`
	Installed bool   `json:"installed"`  // both skills are there
	UpToDate  bool   `json:"up_to_date"` // the same as the ones built into this a2h
}

// ListSkills lists the recorded skill directories.
func (s *Service) ListSkills() ([]SkillDir, error) {
	builtin, _ := s.builtinSkills()
	out := []SkillDir{}
	for _, d := range s.skillDirs() {
		sd := SkillDir{Dir: d, Installed: true, UpToDate: builtin != nil}
		for _, name := range update.SkillNames {
			if _, err := os.Stat(filepath.Join(d, name, "SKILL.md")); err != nil {
				sd.Installed, sd.UpToDate = false, false
			}
		}
		for p, b := range builtin {
			if got, err := os.ReadFile(filepath.Join(d, filepath.FromSlash(p))); err != nil || !bytes.Equal(got, b) {
				sd.UpToDate = false
			}
		}
		out = append(out, sd)
	}
	return out, nil
}
