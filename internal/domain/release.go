package domain

// Release is a published a2h release: its tag (v0.8.0), release notes and
// downloadable files.
type Release struct {
	Tag        string         `json:"tag"`
	Name       string         `json:"name,omitempty"`
	Notes      string         `json:"notes,omitempty"`
	URL        string         `json:"url,omitempty"` // the release page
	Prerelease bool           `json:"prerelease,omitempty"`
	Assets     []ReleaseAsset `json:"assets"`
}

// ReleaseAsset is one file attached to a release.
type ReleaseAsset struct {
	Name string `json:"name"`
	URL  string `json:"url"` // where to download it
}

// Asset returns the asset with this file name, or nil.
func (r *Release) Asset(name string) *ReleaseAsset {
	for i := range r.Assets {
		if r.Assets[i].Name == name {
			return &r.Assets[i]
		}
	}
	return nil
}
