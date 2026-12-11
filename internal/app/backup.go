package app

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/policy"
	"github.com/chenhg5/agent2human/internal/port"
)

// A backup is one .tar.gz file: manifest.json, a consistent snapshot of the
// database (a2h.db) and the avatars (avatars/<id>.<ext>, avatars/setup/...).
// Nothing else from the home goes in: not the web page's sign-in state and
// log (ui.json, ui_sessions.json, ui.log), not update.json or skills.json,
// and no keys (a judge keeps only the name of the variable that holds one).

// BackupFormat is the version of the backup file layout.
const BackupFormat = 1

// BackupsDir holds the automatic backups made before a restore.
const BackupsDir = "backups"

// Limits on what a restore reads.
const (
	MaxBackupBytes   = 1 << 30 // the archive and everything in it
	maxManifestBytes = 1 << 20
)

// BackupManifest describes a backup.
type BackupManifest struct {
	Format        int            `json:"format"`
	A2HVersion    string         `json:"a2h_version"`
	SchemaVersion int            `json:"schema_version"`
	PolicyFormat  int            `json:"policy_format"`
	CreatedAt     string         `json:"created_at"`
	Counts        map[string]int `json:"counts"` // contacts, groups, rules, formats, voice_examples, voice_corrections, messages, checks, approvals, policy_versions
	Avatars       int            `json:"avatars"`
	Files         []BackupFile   `json:"files"`
}

// BackupFile is one file in a backup, with its checksum.
type BackupFile struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// BackupResult is the outcome of backup create.
type BackupResult struct {
	File     string          `json:"file"`
	Bytes    int64           `json:"bytes"`
	Manifest *BackupManifest `json:"manifest"`
	// Contains says what the file holds, as a reminder that it is private.
	Contains string `json:"contains"`
}

const backupContains = "contacts, rules, message log, checks, approvals, voice samples and avatars: keep it private, never send it to anyone"

// CreateBackup writes a backup to output (default: a2h-backup-<time>.tar.gz
// in the current directory), owner-only. The file must not exist yet.
func (s *Service) CreateBackup(output string) (*BackupResult, error) {
	if output == "" {
		output = "a2h-backup-" + time.Now().UTC().Format("20060102-150405") + ".tar.gz"
	}
	f, err := os.OpenFile(output, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return nil, Conflict("file_exists", "choose another --output, or move the existing file away", "%s already exists", output)
		}
		return nil, Invalid("cannot_write", "check that the directory exists and is writable", "cannot create %s: %v", output, err)
	}
	m, werr := s.WriteBackup(f)
	cerr := f.Close()
	if werr == nil && cerr != nil {
		werr = Internal(cerr, "check the disk space")
	}
	if werr != nil {
		os.Remove(output)
		return nil, werr
	}
	fi, _ := os.Stat(output)
	abs, _ := filepath.Abs(output)
	return &BackupResult{File: abs, Bytes: fi.Size(), Manifest: m, Contains: backupContains}, nil
}

// WriteBackup writes a backup of this home to w.
func (s *Service) WriteBackup(w io.Writer) (*BackupManifest, error) {
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	ctx := context.Background()
	stage, err := os.MkdirTemp(s.Home, ".backup-")
	if err != nil {
		st.Close()
		return nil, Internal(err, "check that "+s.Home+" is writable")
	}
	defer os.RemoveAll(stage)
	db := filepath.Join(stage, DBFile)
	m := &BackupManifest{Format: BackupFormat, A2HVersion: s.Version, PolicyFormat: domain.PolicyFormat, CreatedAt: time.Now().UTC().Format(time.RFC3339)}
	err = st.SnapshotTo(ctx, db)
	if err == nil {
		m.SchemaVersion, err = st.SchemaVersion(ctx)
	}
	if err == nil {
		m.Counts, err = st.Counts(ctx)
	}
	st.Close()
	if err != nil {
		return nil, Internal(err, "")
	}
	// Every file: the database, then the avatars, by name.
	type entry struct{ name, src string }
	entries := []entry{{DBFile, db}}
	for _, name := range s.avatarFiles() {
		entries = append(entries, entry{name, filepath.Join(s.Home, filepath.FromSlash(name))})
		m.Avatars++
	}
	for _, e := range entries {
		sum, size, err := fileSum(e.src)
		if err != nil {
			return nil, Internal(err, "")
		}
		m.Files = append(m.Files, BackupFile{Name: e.name, Size: size, SHA256: sum})
	}
	manifest, _ := json.MarshalIndent(m, "", "  ")
	gz := gzip.NewWriter(w)
	tw := tar.NewWriter(gz)
	now := time.Now().UTC()
	if err := tw.WriteHeader(&tar.Header{Name: "manifest.json", Mode: 0o600, Size: int64(len(manifest)), ModTime: now, Typeflag: tar.TypeReg}); err != nil {
		return nil, Internal(err, "")
	}
	if _, err := tw.Write(manifest); err != nil {
		return nil, Internal(err, "")
	}
	for i, e := range entries {
		if err := addFile(tw, e.name, e.src, m.Files[i].Size, now); err != nil {
			return nil, Internal(err, "")
		}
	}
	if err := tw.Close(); err != nil {
		return nil, Internal(err, "")
	}
	if err := gz.Close(); err != nil {
		return nil, Internal(err, "")
	}
	return m, nil
}

func addFile(tw *tar.Writer, name, src string, size int64, mod time.Time) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: size, ModTime: mod, Typeflag: tar.TypeReg}); err != nil {
		return err
	}
	_, err = io.CopyN(tw, f, size)
	return err
}

func fileSum(p string) (string, int64, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	return hex.EncodeToString(h.Sum(nil)), n, err
}

// avatarFiles lists the stored avatars as archive names, sorted.
func (s *Service) avatarFiles() []string {
	var out []string
	for _, dir := range []string{"", "setup"} {
		entries, err := os.ReadDir(filepath.Join(s.avatarDir(), dir))
		if err != nil {
			continue
		}
		for _, e := range entries {
			name := path.Join("avatars", dir, e.Name())
			if e.Type().IsRegular() && validBackupName(name) {
				out = append(out, name)
			}
		}
	}
	sort.Strings(out)
	return out
}

// validBackupName accepts only the names a2h writes: manifest.json, a2h.db,
// avatars/<id>.<ext> and avatars/setup/<id>.<ext>.
func validBackupName(name string) bool {
	switch name {
	case "manifest.json", DBFile:
		return true
	}
	rest, ok := strings.CutPrefix(name, "avatars/")
	if !ok {
		return false
	}
	rest = strings.TrimPrefix(rest, "setup/")
	id, ext, ok := strings.Cut(rest, ".")
	_, known := domain.AvatarTypes[ext]
	return ok && known && domain.ValidID(id)
}

// RestoreOptions control RestoreBackup.
type RestoreOptions struct {
	DryRun  bool // check and compare, change nothing
	Confirm bool // the user agreed to replace everything (--yes)
}

// RestoreResult is the outcome of backup restore.
type RestoreResult struct {
	File     string          `json:"file"`
	Manifest *BackupManifest `json:"manifest"`
	// Backup are the backup's counts after migrating it to this a2h's
	// schema; Current the data it replaces (null for an empty home).
	Backup        map[string]int        `json:"backup"`
	Current       map[string]int        `json:"current"`
	Changes       []Change              `json:"changes"`
	DryRun        bool                  `json:"dry_run,omitempty"`
	Migrated      bool                  `json:"migrated"` // the backup's schema was older and was upgraded
	AutoBackup    string                `json:"auto_backup,omitempty"`
	PolicyVersion *domain.PolicyVersion `json:"policy_version,omitempty"`
	Note          string                `json:"note"`
}

func invalidBackup(format string, args ...any) *Error {
	return Invalid("invalid_backup", "use a file made by a2h backup create, unchanged", format, args...)
}

// RestoreBackup replaces this home's data with the backup read from r
// (name labels it in records). It checks everything first; with a dry run
// it only compares. A real restore needs Confirm, backs up the current data
// to backups/ first and swaps the files in without leaving half of them.
func (s *Service) RestoreBackup(r io.Reader, name string, opts RestoreOptions) (*RestoreResult, error) {
	if err := os.MkdirAll(s.Home, 0o700); err != nil {
		return nil, Internal(err, "check that the parent of "+s.Home+" is writable, or set A2H_HOME")
	}
	stage, err := os.MkdirTemp(s.Home, ".restore-")
	if err != nil {
		return nil, Internal(err, "check that "+s.Home+" is writable")
	}
	defer os.RemoveAll(stage)
	m, err := readBackup(r, stage)
	if err != nil {
		return nil, err
	}
	known := len(s.Stores.Migrations())
	if m.SchemaVersion > known {
		return nil, Conflict("backup_too_new", "update a2h first (a2h self-update), then restore again",
			"the backup was made by a newer a2h (schema %d; this a2h knows %d)", m.SchemaVersion, known)
	}
	ctx := context.Background()
	staged := &Service{Home: stage, Stores: s.Stores, Version: s.Version}
	if err := checkStaged(ctx, s.Stores, staged.DBPath(), m.SchemaVersion); err != nil {
		return nil, err
	}
	res := &RestoreResult{File: name, Manifest: m, Migrated: m.SchemaVersion < known}
	st, err := staged.open() // migrates the copy to this a2h's schema
	if err != nil {
		return nil, invalidBackup("the backup's database cannot be opened: %v", err)
	}
	res.Backup, err = st.Counts(ctx)
	st.Close()
	if err != nil {
		return nil, Internal(err, "")
	}
	if exists(s.DBPath()) {
		cur, err := s.open()
		if err != nil {
			return nil, err
		}
		res.Current, err = cur.Counts(ctx)
		cur.Close()
		if err != nil {
			return nil, Internal(err, "")
		}
	}
	res.Changes = []Change{{Op: "replace", Kind: "database", Target: s.DBPath(), Detail: "everything is replaced by the backup's data"},
		{Op: "replace", Kind: "avatars", Target: s.avatarDir(), Detail: fmt.Sprintf("%d in the backup", m.Avatars)}}
	res.Note = "a restore replaces all data; the current data is backed up to " + filepath.Join(s.Home, BackupsDir) + " first"
	if opts.DryRun {
		res.DryRun = true
		return res, nil
	}
	if !opts.Confirm {
		e := Invalid("confirmation_required", "show the user the comparison (--dry-run), and only after they agree run it again with --yes (HTTP ?confirm=1)",
			"a restore replaces all of a2h's data on this machine")
		e.Details = map[string]any{"backup": res.Backup, "current": res.Current}
		return nil, e
	}
	if res.Current != nil {
		dir := filepath.Join(s.Home, BackupsDir)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, Internal(err, "check that "+dir+" is writable")
		}
		auto, err := s.CreateBackup(freeName(filepath.Join(dir, "pre-restore-"+time.Now().UTC().Format("20060102-150405")), ".tar.gz"))
		if err != nil {
			return nil, err
		}
		res.AutoBackup = auto.File
	}
	if err := s.swapIn(stage); err != nil {
		return nil, Internal(err, "nothing was replaced; the current data is as it was")
	}
	// Record the restore as a policy version, for policy history.
	if st, err := s.open(); err == nil {
		defer st.Close()
		if p, err := st.LoadPolicy(ctx); err == nil {
			_, hash := policy.Snapshot(p)
			rec := s.record(port.PolicyRecord{Hash: hash, Source: "restore:" + filepath.Base(name),
				Changes: []policy.Change{{Op: "update", Kind: "backup", Target: filepath.Base(name)}}})
			if pv, err := st.SavePolicy(ctx, p, rec); err == nil {
				res.PolicyVersion = pv
			}
		}
	}
	return res, nil
}

// freeName is base+ext, or base-2+ext, base-3+ext, ... when taken.
func freeName(base, ext string) string {
	p := base + ext
	for i := 2; exists(p); i++ {
		p = fmt.Sprintf("%s-%d%s", base, i, ext)
	}
	return p
}

// checkStaged opens the backup's database as it is: it must pass SQLite's
// integrity check and have the schema its manifest names.
func checkStaged(ctx context.Context, stores port.StoreFactory, db string, schema int) error {
	st, err := stores.Open(db)
	if err != nil {
		return invalidBackup("the backup's database cannot be opened: %v", err)
	}
	defer st.Close()
	if err := st.IntegrityCheck(ctx); err != nil {
		return invalidBackup("the backup's database is damaged: %v", err)
	}
	v, err := st.SchemaVersion(ctx)
	if err != nil {
		return invalidBackup("the backup's database cannot be read: %v", err)
	}
	if v != schema {
		return invalidBackup("the backup's database has schema %d but its manifest says %d", v, schema)
	}
	return nil
}

// swapIn moves the staged database and avatars into the home. The avatars
// move first and are put back if the database cannot be replaced, so a
// failure leaves the current data as it was. Every rename stays within the
// home (one file system), which makes each of them atomic.
func (s *Service) swapIn(stage string) error {
	newAvatars := filepath.Join(stage, "avatars")
	oldAvatars := filepath.Join(stage, "avatars.old")
	hadAvatars := exists(s.avatarDir())
	if hadAvatars {
		if err := os.Rename(s.avatarDir(), oldAvatars); err != nil {
			return err
		}
	}
	if exists(newAvatars) {
		if err := os.Rename(newAvatars, s.avatarDir()); err != nil {
			if hadAvatars {
				os.Rename(oldAvatars, s.avatarDir())
			}
			return err
		}
	}
	// A rollback journal left by a crash belongs to the old database.
	os.Remove(s.DBPath() + "-journal")
	if err := os.Rename(filepath.Join(stage, DBFile), s.DBPath()); err != nil {
		os.RemoveAll(s.avatarDir())
		if hadAvatars {
			os.Rename(oldAvatars, s.avatarDir())
		}
		return err
	}
	return nil
}

// readBackup unpacks a backup into dir, refusing anything a2h does not
// write (other names, links, paths outside, duplicates, oversized
// entries) and checking every file against the manifest.
func readBackup(r io.Reader, dir string) (*BackupManifest, error) {
	gz, err := gzip.NewReader(io.LimitReader(r, MaxBackupBytes))
	if err != nil {
		return nil, invalidBackup("not a gzip file: %v", err)
	}
	defer gz.Close()
	tr := tar.NewReader(io.LimitReader(gz, MaxBackupBytes))
	var manifest []byte
	sums := map[string]BackupFile{}
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, invalidBackup("cannot read the archive: %v", err)
		}
		name := h.Name
		if h.Typeflag == tar.TypeDir && (name == "avatars/" || name == "avatars/setup/") {
			continue
		}
		if h.Typeflag != tar.TypeReg || path.Clean(name) != name || !validBackupName(name) {
			return nil, invalidBackup("unexpected entry %q", name)
		}
		if _, dup := sums[name]; dup || (name == "manifest.json" && manifest != nil) {
			return nil, invalidBackup("entry %q appears twice", name)
		}
		limit := int64(MaxBackupBytes)
		switch {
		case name == "manifest.json":
			limit = maxManifestBytes
		case strings.HasPrefix(name, "avatars/"):
			limit = domain.MaxAvatarBytes
		}
		if h.Size < 0 || h.Size > limit {
			return nil, invalidBackup("entry %q is too large", name)
		}
		if name == "manifest.json" {
			if manifest, err = io.ReadAll(io.LimitReader(tr, limit)); err != nil {
				return nil, invalidBackup("cannot read the manifest: %v", err)
			}
			continue
		}
		dst := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
			return nil, Internal(err, "")
		}
		f, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return nil, Internal(err, "")
		}
		hs := sha256.New()
		n, err := io.Copy(io.MultiWriter(f, hs), io.LimitReader(tr, limit+1))
		f.Close()
		if err != nil {
			return nil, invalidBackup("cannot read %q: %v", name, err)
		}
		if n > limit {
			return nil, invalidBackup("entry %q is too large", name)
		}
		sums[name] = BackupFile{Name: name, Size: n, SHA256: hex.EncodeToString(hs.Sum(nil))}
	}
	if manifest == nil {
		return nil, invalidBackup("no manifest.json")
	}
	var m BackupManifest
	if err := json.Unmarshal(manifest, &m); err != nil {
		return nil, invalidBackup("manifest.json is not valid: %v", err)
	}
	if m.Format != BackupFormat {
		return nil, invalidBackup("backup format %d; this a2h reads format %d", m.Format, BackupFormat)
	}
	if _, ok := sums[DBFile]; !ok {
		return nil, invalidBackup("no database in the backup")
	}
	if len(m.Files) != len(sums) {
		return nil, invalidBackup("the manifest lists %d files, the archive holds %d", len(m.Files), len(sums))
	}
	for _, f := range m.Files {
		got, ok := sums[f.Name]
		if !ok || got.Size != f.Size || got.SHA256 != f.SHA256 {
			return nil, invalidBackup("%q does not match its manifest entry: the file was changed or damaged", f.Name)
		}
	}
	return &m, nil
}

// SavedBackup is a backup in backups/ (made before a restore).
type SavedBackup struct {
	File      string          `json:"file"`
	Bytes     int64           `json:"bytes"`
	CreatedAt string          `json:"created_at"`
	Manifest  *BackupManifest `json:"manifest,omitempty"`
}

// ListBackups lists the automatic backups in backups/, newest first.
func (s *Service) ListBackups() ([]SavedBackup, error) {
	dir := filepath.Join(s.Home, BackupsDir)
	entries, err := os.ReadDir(dir)
	out := []SavedBackup{}
	if err != nil {
		return out, nil
	}
	for _, e := range entries {
		if !e.Type().IsRegular() || !strings.HasSuffix(e.Name(), ".tar.gz") {
			continue
		}
		p := filepath.Join(dir, e.Name())
		fi, err := e.Info()
		if err != nil {
			continue
		}
		b := SavedBackup{File: p, Bytes: fi.Size(), CreatedAt: fi.ModTime().UTC().Format(time.RFC3339)}
		if f, err := os.Open(p); err == nil {
			b.Manifest = peekManifest(f)
			f.Close()
		}
		if b.Manifest != nil {
			b.CreatedAt = b.Manifest.CreatedAt
		}
		out = append(out, b)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt > out[j].CreatedAt })
	return out, nil
}

// peekManifest reads a backup's manifest (the first entry), or nil.
func peekManifest(r io.Reader) *BackupManifest {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return nil
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	h, err := tr.Next()
	if err != nil || h.Name != "manifest.json" || h.Size > maxManifestBytes {
		return nil
	}
	var m BackupManifest
	if json.NewDecoder(io.LimitReader(tr, maxManifestBytes)).Decode(&m) != nil {
		return nil
	}
	return &m
}
