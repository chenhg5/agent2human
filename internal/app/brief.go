package app

import (
	"context"
	"errors"
	"strings"

	"github.com/chenhg5/agent2human/internal/resolve"
)

// Brief resolves the communication brief for writing to contacts `to` in a
// scenario (and optionally on a channel), from the stored policy.
func (s *Service) Brief(to []string, scenario, channel string) (*resolve.Brief, error) {
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	ctx := context.Background()
	p, err := st.LoadPolicy(ctx)
	if err != nil {
		return nil, Internal(err, "")
	}
	pv, err := st.LatestPolicyVersion(ctx)
	if err != nil {
		return nil, Internal(err, "")
	}
	in := resolve.Input{To: to, Scenario: scenario, Channel: channel}
	if pv != nil {
		in.PolicyVersion = pv.ID
	}
	b, err := resolve.Resolve(p, in)
	var nf *resolve.NotFoundError
	if errors.As(err, &nf) {
		switch nf.Kind {
		case "contact":
			return nil, NotFound("contact_not_found", "find the contact id with a2h contact find --query <name> or --role <role>", "%s", nf.Error())
		case "scenario":
			ids := []string{}
			for _, sc := range p.Scenarios {
				ids = append(ids, sc.ID)
			}
			return nil, NotFound("scenario_not_found", "run a2h scenario list; ids: "+strings.Join(ids, ", "), "%s", nf.Error())
		default:
			return nil, NotFound("channel_not_found", "omit --channel or add the channel to the policy pack (docs/policy.md)", "%s", nf.Error())
		}
	}
	if err != nil {
		return nil, Internal(err, "")
	}
	return b, nil
}
