// Package update holds the pure parts of a2h self-update: comparing
// versions, naming the package for a platform, checking a download against
// checksums.txt, reading the binary and skills out of a package, and
// summarizing release notes. It does no I/O; the app layer downloads and
// writes files.
package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"path"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// ChecksumsFile is the name of the checksum list attached to each release.
const ChecksumsFile = "checksums.txt"

// SkillNames are the skill folders a2h ships and owns. Updating skills
// replaces these folders and nothing else.
var SkillNames = []string{"a2h-communicate", "a2h-setup"}

// Version is a parsed vMAJOR.MINOR.PATCH[-pre] version.
type Version struct {
	Major, Minor, Patch int
	Pre                 string
	ok                  bool
}

// Parse reads "v1.2.3", "1.2.3" or "v1.2.3-rc.1". Anything else (such as
// "dev" or a pseudo-version build) parses as not ok and sorts below every
// release.
func Parse(s string) Version {
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	core, pre, _ := strings.Cut(s, "-")
	core, _, _ = strings.Cut(core, "+")
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return Version{}
	}
	var n [3]int
	for i, p := range parts {
		v, err := strconv.Atoi(p)
		if err != nil || v < 0 {
			return Version{}
		}
		n[i] = v
	}
	return Version{Major: n[0], Minor: n[1], Patch: n[2], Pre: pre, ok: true}
}

// Valid reports whether the version parsed.
func (v Version) Valid() bool { return v.ok }

// Tag is the version as a release tag, "v1.2.3".
func (v Version) Tag() string {
	t := fmt.Sprintf("v%d.%d.%d", v.Major, v.Minor, v.Patch)
	if v.Pre != "" {
		t += "-" + v.Pre
	}
	return t
}

// Compare returns -1, 0 or 1 as a is older than, the same as or newer than
// b. A version that does not parse is older than any that does; a
// pre-release is older than its release.
func Compare(a, b string) int {
	va, vb := Parse(a), Parse(b)
	switch {
	case !va.ok && !vb.ok:
		return 0
	case !va.ok:
		return -1
	case !vb.ok:
		return 1
	}
	for _, d := range [][2]int{{va.Major, vb.Major}, {va.Minor, vb.Minor}, {va.Patch, vb.Patch}} {
		if d[0] != d[1] {
			if d[0] < d[1] {
				return -1
			}
			return 1
		}
	}
	if ra, rb := rank(va.Pre), rank(vb.Pre); ra != rb {
		if ra < rb {
			return -1
		}
		return 1
	}
	switch {
	case va.Pre == vb.Pre:
		return 0
	case va.Pre < vb.Pre:
		return -1
	}
	return 1
}

// describeSuffix is what git describe adds after a tag: commits since it,
// the commit, and -dirty ("13-g717ff20-dirty").
var describeSuffix = regexp.MustCompile(`^[0-9]+-g[0-9a-f]+(-dirty)?$`)

// rank orders the same core version: a pre-release (v0.8.0-rc.1), then
// the release, then a build made after it (v0.8.0-13-g717ff20).
func rank(pre string) int {
	switch {
	case pre == "":
		return 1
	case describeSuffix.MatchString(pre):
		return 2
	}
	return 0
}

// PackageName is the package's folder name inside the archive,
// a2h_0.8.0_linux_amd64.
func PackageName(tag, goos, goarch string) string {
	return fmt.Sprintf("a2h_%s_%s_%s", strings.TrimPrefix(tag, "v"), goos, goarch)
}

// AssetName is the release file for a platform: a .zip on Windows, a
// .tar.gz elsewhere (scripts/dist.sh).
func AssetName(tag, goos, goarch string) string {
	if goos == "windows" {
		return PackageName(tag, goos, goarch) + ".zip"
	}
	return PackageName(tag, goos, goarch) + ".tar.gz"
}

// BinaryName is the executable's file name on a platform.
func BinaryName(goos string) string {
	if goos == "windows" {
		return "a2h.exe"
	}
	return "a2h"
}

// Checksum finds name's SHA-256 in a checksums.txt ("<hex>  <name>" lines,
// as sha256sum writes them).
func Checksum(checksums []byte, name string) (string, bool) {
	for _, line := range strings.Split(string(checksums), "\n") {
		f := strings.Fields(line)
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name && len(f[0]) == 64 {
			return strings.ToLower(f[0]), true
		}
	}
	return "", false
}

// SHA256 is the hex SHA-256 of data.
func SHA256(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// Package is what a2h takes out of a release package: the executable and
// the files of its own skills (paths relative to the skills folder, e.g.
// "a2h-setup/SKILL.md").
type Package struct {
	Binary []byte
	Skills map[string][]byte
}

// maxFile caps any one file read out of a package.
const maxFile = 256 << 20

// Extract reads the binary and skills out of a package (.tar.gz or .zip,
// by assetName) whose files sit in the folder pkg. A package without the
// binary is an error; one without skills is not.
func Extract(archive []byte, assetName, pkg, goos string) (*Package, error) {
	out := &Package{Skills: map[string][]byte{}}
	bin := path.Join(pkg, BinaryName(goos))
	take := func(name string, r io.Reader) error {
		name = path.Clean(strings.TrimPrefix(name, "./"))
		if name == bin {
			b, err := readAll(r)
			out.Binary = b
			return err
		}
		rest, ok := strings.CutPrefix(name, pkg+"/skills/")
		if !ok {
			return nil
		}
		skill, _, _ := strings.Cut(rest, "/")
		for _, s := range SkillNames {
			if skill == s && strings.Contains(rest, "/") && !strings.Contains(rest, "..") && !strings.HasSuffix(rest, ".go") {
				b, err := readAll(r)
				out.Skills[rest] = b
				return err
			}
		}
		return nil
	}
	var err error
	if strings.HasSuffix(assetName, ".zip") {
		err = extractZip(archive, take)
	} else {
		err = extractTarGz(archive, take)
	}
	if err != nil {
		return nil, err
	}
	if len(out.Binary) == 0 {
		return nil, fmt.Errorf("the package has no %s", bin)
	}
	return out, nil
}

func readAll(r io.Reader) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, maxFile+1))
	if err == nil && len(b) > maxFile {
		err = fmt.Errorf("a file in the package is larger than %d MB", maxFile>>20)
	}
	return b, err
}

func extractTarGz(archive []byte, take func(string, io.Reader) error) error {
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return fmt.Errorf("not a .tar.gz package: %w", err)
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("broken package: %w", err)
		}
		if h.Typeflag != tar.TypeReg {
			continue
		}
		if err := take(h.Name, tr); err != nil {
			return err
		}
	}
}

func extractZip(archive []byte, take func(string, io.Reader) error) error {
	zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return fmt.Errorf("not a .zip package: %w", err)
	}
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return fmt.Errorf("broken package: %w", err)
		}
		err = take(f.Name, rc)
		rc.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// Highlights picks the gist of release notes: the first one or two list
// items (or lines), without Markdown emphasis, at most 200 characters.
func Highlights(notes string) string {
	var picked []string
	for _, line := range strings.Split(notes, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if len(picked) > 0 && !strings.HasPrefix(line, "- ") && !strings.HasPrefix(line, "* ") {
			continue
		}
		line = strings.TrimLeft(line, "-* ")
		line = strings.ReplaceAll(line, "**", "")
		line = strings.ReplaceAll(line, "`", "")
		if line != "" {
			picked = append(picked, line)
		}
		if len(picked) == 2 {
			break
		}
	}
	s := strings.Join(picked, " ")
	if utf8.RuneCountInString(s) > 200 {
		s = string([]rune(s)[:199]) + "…"
	}
	return s
}
