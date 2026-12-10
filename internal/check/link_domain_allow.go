package check

import (
	"net/url"
	"regexp"
	"strings"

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
	var reasons []string
	for _, m := range linkRE.FindAllStringIndex(in.Text, -1) {
		raw := in.Text[m[0]:m[1]]
		if reason := linkProblem(raw, domains); reason != "" {
			e := evidenceAt(in.Text, m[0], m[1])
			e.Note = reason
			ev = append(ev, e)
			reasons = append(reasons, reason)
		}
	}
	if len(ev) == 0 {
		return port.CheckResult{Pass: true}
	}
	return port.CheckResult{Evidence: ev,
		Suggestion: "只用 https 链接，并且域名属于：" + strings.Join(domains, "、") + "；不要在链接里带用户名或密码"}
}

// linkProblem explains why a link is not allowed, or returns "".
func linkProblem(raw string, domains []string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "not a valid URL"
	}
	if !strings.EqualFold(u.Scheme, "https") {
		return "scheme " + strings.ToLower(u.Scheme) + " is not allowed; use https"
	}
	if u.User != nil {
		return "URLs with a user name or password are not allowed"
	}
	host := strings.ToLower(u.Hostname())
	for _, d := range domains {
		d = strings.ToLower(strings.TrimPrefix(d, "."))
		if host == d || strings.HasSuffix(host, "."+d) {
			return ""
		}
	}
	return "domain " + host + " is not in the allowed list"
}
