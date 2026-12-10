package check

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/port"
)

func init() { Checkers.Register("link_domain_allow", linkDomainAllow{}) }

// linkDomainAllow allows only https links to listed domains (or their
// subdomains). javascript:, file:, data: and other schemes, http, and URLs
// with a user name or password fail.
type linkDomainAllow struct{}

func (linkDomainAllow) Name() string { return "link_domain_allow" }

var linkRE = regexp.MustCompile(`(?i)\b(?:https?|ftp|file|javascript|data|vbscript|mailto):[^\s<>"'，。；、）】」]+`)

func (linkDomainAllow) Check(in port.CheckInput) port.CheckResult {
	domains := stringsParam(in.Params, "domains")
	var ev []port.Evidence
	for _, m := range linkRE.FindAllStringIndex(in.Text, -1) {
		raw := in.Text[m[0]:m[1]]
		if reason := linkProblem(raw, domains); !reason.IsZero() {
			e := evidenceAt(in.Text, m[0], m[1])
			e.Note = reason
			ev = append(ev, e)
		}
	}
	if len(ev) == 0 {
		return port.CheckResult{Pass: true}
	}
	return port.CheckResult{Evidence: ev,
		Suggestion: domain.Msg("link.suggest", domains)}
}

// linkProblem explains why a link is not allowed, or returns a zero message.
func linkProblem(raw string, domains []string) domain.Message {
	u, err := url.Parse(raw)
	if err != nil {
		return domain.Msg("link.invalid")
	}
	if !strings.EqualFold(u.Scheme, "https") {
		return domain.Msg("link.scheme", strings.ToLower(u.Scheme))
	}
	if u.User != nil {
		return domain.Msg("link.credentials")
	}
	host := strings.ToLower(u.Hostname())
	for _, d := range domains {
		d = strings.ToLower(strings.TrimPrefix(d, "."))
		if host == d || strings.HasSuffix(host, "."+d) {
			return domain.Message{}
		}
	}
	return domain.Msg("link.domain", host)
}
