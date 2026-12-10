package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/chenhg5/agent2human/internal/domain"
)

// Avatars live in $A2H_HOME/avatars as <contact id>.<png|jpg|webp>, only on
// this machine: no export carries them. Setup keeps imported ones under
// avatars/setup until apply.

func (s *Service) avatarDir() string { return filepath.Join(s.Home, "avatars") }

// avatarPath returns the stored avatar of a contact, or "".
func (s *Service) avatarPath(id string) string {
	if !domain.ValidID(id) {
		return ""
	}
	for ext := range domain.AvatarTypes {
		p := filepath.Join(s.avatarDir(), id+"."+ext)
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

var (
	errAvatarTooLarge = fmt.Errorf("larger than %d KB", domain.MaxAvatarBytes>>10)
	errAvatarType     = errors.New("not a PNG, JPEG or WebP image")
)

// readAvatar reads an image file, refusing large files before reading.
func readAvatar(path string) ([]byte, error) {
	fi, err := os.Stat(path)
	if err != nil || fi.IsDir() {
		return nil, errors.New("cannot read the file")
	}
	if fi.Size() > domain.MaxAvatarBytes {
		return nil, errAvatarTooLarge
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, errors.New("cannot read the file")
	}
	return data, checkAvatar(data)
}

func checkAvatar(data []byte) error {
	if len(data) > domain.MaxAvatarBytes {
		return errAvatarTooLarge
	}
	if domain.ImageType(data) == "" {
		return errAvatarType
	}
	return nil
}

// writeAvatar stores data as avatars/<name>.<ext>, replacing other types,
// and returns the path relative to the avatar directory.
func (s *Service) writeAvatar(name string, data []byte) (string, error) {
	ext := domain.ImageType(data)
	dir := filepath.Join(s.avatarDir(), filepath.Dir(name))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	base := filepath.Base(name)
	for e := range domain.AvatarTypes {
		os.Remove(filepath.Join(dir, base+"."+e))
	}
	rel := filepath.Join(filepath.Dir(name), base+"."+ext)
	return rel, os.WriteFile(filepath.Join(s.avatarDir(), rel), data, 0o600)
}

func (s *Service) removeAvatar(id string) {
	for e := range domain.AvatarTypes {
		os.Remove(filepath.Join(s.avatarDir(), id+"."+e))
	}
}

// ContactAvatar returns a contact's avatar image and its content type.
func (s *Service) ContactAvatar(id string) ([]byte, string, error) {
	p, err := s.load()
	if err != nil {
		return nil, "", err
	}
	if p.Contact(id) == nil {
		return nil, "", contactNotFound(id)
	}
	path := s.avatarPath(id)
	if path == "" {
		return nil, "", NotFound("no_avatar", "add one with a2h contact update --id "+id+" --avatar <file>", "contact %q has no avatar", id)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, "", Internal(err, "")
	}
	ext := domain.ImageType(data)
	if ext == "" {
		return nil, "", NotFound("no_avatar", "replace it with a2h contact update --id "+id+" --avatar <file>", "the stored avatar of %q is not an image", id)
	}
	return data, domain.AvatarTypes[ext], nil
}

// importAvatars stores the avatars of new candidates under avatars/setup:
// from avatar_file, or with fetch from avatar_url. Problems are warnings
// naming the candidate, never the file or URL.
func (s *Service) importAvatars(cands []domain.SetupCandidate, fetch bool) []string {
	var warnings []string
	warn := func(c *domain.SetupCandidate, format string, args ...any) {
		warnings = append(warnings, fmt.Sprintf("%s (%s): avatar not stored: ", c.ID, c.Name)+fmt.Sprintf(format, args...))
	}
	for i := range cands {
		c := &cands[i]
		var data []byte
		var err error
		switch {
		case c.AvatarFile != "":
			data, err = readAvatar(c.AvatarFile)
		case c.AvatarURL != "" && !fetch:
			warn(c, "it has only avatar_url; pass --fetch-avatars to download it")
			continue
		case c.AvatarURL != "" && s.Fetch == nil:
			warn(c, "downloading is not available in this build")
			continue
		case c.AvatarURL != "":
			data, err = s.Fetch.FetchImage(context.Background(), c.AvatarURL, domain.MaxAvatarBytes)
			if err == nil {
				err = checkAvatar(data)
			}
		default:
			continue
		}
		if err != nil {
			warn(c, "%v", err)
			continue
		}
		rel, err := s.writeAvatar(filepath.Join("setup", c.ID), data)
		if err != nil {
			warn(c, "cannot write it")
			continue
		}
		c.Avatar = rel
	}
	return warnings
}

// placeAvatars gives contacts written by setup the avatar imported for
// them, unless they have one already.
func (s *Service) placeAvatars(cands []domain.SetupCandidate) {
	for _, c := range cands {
		if c.Avatar == "" || c.ContactID == "" || s.avatarPath(c.ContactID) != "" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(s.avatarDir(), c.Avatar))
		if err != nil || checkAvatar(data) != nil {
			continue
		}
		s.writeAvatar(c.ContactID, data)
	}
}
