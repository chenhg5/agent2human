package domain

// Format and Identity are optional communication settings.
type Format struct {
	Layout          *string `yaml:"layout,omitempty" json:"layout,omitempty"`
	DetailsMaxLines *int    `yaml:"details_max_lines,omitempty" json:"details_max_lines,omitempty"`
	// Template is the id of the message format (policy formats) drafts on
	// this layer are written in.
	Template *string `yaml:"template,omitempty" json:"template,omitempty"`
}

type IdentityFormat struct {
	Mode   *string `yaml:"mode,omitempty" json:"mode,omitempty"`
	Footer *string `yaml:"footer,omitempty" json:"footer,omitempty"`
}

// Capabilities say how a message can be laid out on a platform: cards,
// folded details, a footer, Markdown. They are a2h's internal defaults for
// a few known platforms (ChannelCapabilities), not something users
// configure; any other platform gets plain text.
type Capabilities struct {
	Card        bool `yaml:"card" json:"card"`
	Collapsible bool `yaml:"collapsible" json:"collapsible"`
	Footer      bool `yaml:"footer" json:"footer"`
	Markdown    bool `yaml:"markdown" json:"markdown"`
}

// ChannelCapabilities are the layout capabilities a2h assumes for a
// platform: plain text unless it is one it knows renders more.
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
	// Format and Slots render a draft written in a message format; Card
	// is a card the agent wrote itself, sent as is.
	Format *FormatDef     `json:"format,omitempty"`
	Slots  map[string]any `json:"slots,omitempty"`
	Card   *DraftCard     `json:"card,omitempty"`
}
