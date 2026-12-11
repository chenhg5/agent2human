package check

import (
	"regexp"
	"strings"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/port"
)

func init() { Checkers.Register("internal_links", internalLinks{}) }

// internalLinks fails when a draft contains a link that is not a public
// web page: another scheme than http(s), an IP address, localhost or a
// one-word host, an intranet suffix (.local, .internal, .corp, ...), or a
// Lark/Feishu document. The default packs use it for public posts.
type internalLinks struct{}

func (internalLinks) Name() string { return "internal_links" }

var (
	anyLinkRE = regexp.MustCompile(`(?i)\b(?:[a-z][a-z0-9+.-]*://|www\.)[^\s<>"'，。、；）)\]]+`)
	bareIPRE  = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}(?::\d+)?(?:/[^\s<>"'，。、；）)]*)?`)
	// Hosts of internal documents (any subdomain).
	internalDocHosts = []string{"feishu.cn", "feishu.net", "larksuite.com", "larkoffice.com", "larkenterprise.com"}
	intranetSuffixes = []string{".local", ".localdomain", ".internal", ".intranet", ".corp", ".lan", ".home", ".private", ".intra"}
)

func (internalLinks) Check(in port.CheckInput) port.CheckResult {
	var ev []port.Evidence
	covered := map[int]bool{}
	for _, m := range anyLinkRE.FindAllStringIndex(in.Text, -1) {
		raw := strings.TrimRight(in.Text[m[0]:m[1]], ".,;:!?")
		for i := m[0]; i < m[0]+len(raw); i++ {
			covered[i] = true
		}
		if why := internalLink(raw); why != "" {
			e := evidenceAt(in.Text, m[0], m[0]+len(raw))
			e.Note = domain.Msg("internal_links." + why)
			ev = append(ev, e)
		}
	}
	for _, m := range bareIPRE.FindAllStringIndex(in.Text, -1) {
		if covered[m[0]] {
			continue
		}
		e := evidenceAt(in.Text, m[0], m[1])
		e.Note = domain.Msg("internal_links.ip")
		ev = append(ev, e)
	}
	if len(ev) == 0 {
		return port.CheckResult{Pass: true}
	}
	sortEvidence(ev)
	return port.CheckResult{Evidence: ev, Suggestion: domain.Msg("internal_links.suggest")}
}

var ipv4RE = regexp.MustCompile(`^(?:\d{1,3}\.){3}\d{1,3}$`)

// internalLink says why a link is not public ("scheme", "ip", "host",
// "doc"), or "" for a public web link.
func internalLink(raw string) string {
	s := raw
	scheme, rest, ok := strings.Cut(s, "://")
	if !ok {
		scheme, rest = "https", s // www.
	}
	scheme = strings.ToLower(scheme)
	if scheme != "http" && scheme != "https" {
		return "scheme"
	}
	host := rest
	if i := strings.IndexAny(host, "/?#"); i >= 0 {
		host = host[:i]
	}
	if i := strings.LastIndex(host, "@"); i >= 0 {
		host = host[i+1:]
	}
	host = strings.ToLower(host)
	if strings.HasPrefix(host, "[") {
		return "ip" // IPv6
	}
	if i := strings.LastIndex(host, ":"); i >= 0 {
		host = host[:i]
	}
	if host == "" {
		return "host"
	}
	if ipv4RE.MatchString(host) {
		return "ip"
	}
	if host == "localhost" || !strings.Contains(host, ".") {
		return "host"
	}
	for _, suf := range intranetSuffixes {
		if strings.HasSuffix(host, suf) {
			return "host"
		}
	}
	for _, d := range internalDocHosts {
		if host == d || strings.HasSuffix(host, "."+d) {
			return "doc"
		}
	}
	return ""
}
