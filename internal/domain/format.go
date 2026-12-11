package domain

// Format and Identity are optional communication settings.
type Format struct {
	Layout          *string `yaml:"layout,omitempty" json:"layout,omitempty"`
	DetailsMaxLines *int    `yaml:"details_max_lines,omitempty" json:"details_max_lines,omitempty"`
}

type IdentityFormat struct {
	Mode   *string `yaml:"mode,omitempty" json:"mode,omitempty"`
	Footer *string `yaml:"footer,omitempty" json:"footer,omitempty"`
}

type Capabilities struct {
	Card        bool `yaml:"card" json:"card"`
	Collapsible bool `yaml:"collapsible" json:"collapsible"`
	Footer      bool `yaml:"footer" json:"footer"`
	Markdown    bool `yaml:"markdown" json:"markdown"`
	// Platform limits (defaults a2h ships for public platforms; editable,
	// not authoritative platform rules): the body's and the title's
	// character limits (0: none), whether hashtags are used, and whether
	// the channel is a public feed.
	MaxChars      int  `yaml:"max_chars,omitempty" json:"max_chars,omitempty"`
	TitleMaxChars int  `yaml:"title_max_chars,omitempty" json:"title_max_chars,omitempty"`
	Hashtags      bool `yaml:"hashtags,omitempty" json:"hashtags,omitempty"`
	Public        bool `yaml:"public,omitempty" json:"public,omitempty"`
}

func ChannelCapabilities(id string) Capabilities {
	switch CanonicalPlatform(id) {
	case "lark":
		return Capabilities{Card: true, Collapsible: true, Footer: true, Markdown: true}
	case "slack":
		return Capabilities{Footer: true, Markdown: true}
	case "email":
		return Capabilities{Markdown: true}
	default:
		return Capabilities{}
	}
}

// RenderPlan is captured with a passing check. It contains only message text,
// without the private facts/source notes attached to the draft.
type RenderPlan struct {
	Layout       string       `json:"layout"`
	Identity     string       `json:"identity"`
	Visible      string       `json:"visible_text"`
	Details      string       `json:"details_text"`
	Footer       string       `json:"footer"`
	Lang         string       `json:"lang"`
	Capabilities Capabilities `json:"capabilities"`
}
