package resolve

import "testing"

func TestMessageFormatOmitsFooterForGhostwriting(t *testing.T) {
	brief := &Brief{Knobs: map[string]Knob{
		"identity.mode":   {Value: "as_user"},
		"identity.footer": {Value: "Reply By Agent"},
	}}
	format := messageFormat(brief, nil)
	if format.Identity != "as_user" || format.Footer != "" {
		t.Fatalf("a ghostwritten message must not carry an agent footer: %+v", format)
	}
}
