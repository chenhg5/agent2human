package cli

// Exit codes are part of the public contract (see docs/cli.md). They are
// defined here and nowhere else; never reuse a code for a different meaning.
const (
	ExitOK                    = 0  // success / check passed
	ExitError                 = 1  // general error; read the JSON on stderr
	ExitUsage                 = 2  // invalid arguments or flags
	ExitNotFound              = 3  // contact, rule or command not found
	ExitConflict              = 5  // conflict, e.g. already initialized or identity owned by another contact
	ExitDryRun                = 10 // --dry-run succeeded; nothing was written
	ExitPending               = 11 // approval wait: still pending when the wait ended; not an error
	ExitRevise                = 20 // draft check: a should-level rule failed
	ExitUnjudged              = 21 // draft check: the rules pass, tone is still to judge
	ExitBlocked               = 22 // draft check: a must-level rule failed
	ExitRemoteUnreachable     = 30
	ExitRemoteUnauthorized    = 31
	ExitRemoteBadServerKey    = 32
	ExitRemoteVersionMismatch = 33
)

// ExitCode describes one exit code for help text and `a2h schema`.
type ExitCode struct {
	Code    int    `json:"code"`
	Name    string `json:"name"`
	Meaning string `json:"meaning"`
}

// ExitCodes lists every exit code a2h uses, in ascending order.
var ExitCodes = []ExitCode{
	{ExitOK, "ok", "success; for draft check: good to send (rules and tone checked)"},
	{ExitError, "error", "general error; read the JSON error on stderr"},
	{ExitUsage, "usage", "invalid arguments or flags; fix the call"},
	{ExitNotFound, "not_found", "object not found; list or find it first"},
	{ExitConflict, "conflict", "conflicts with existing state; see the error for the existing object"},
	{ExitDryRun, "dry_run", "dry run succeeded; nothing was written"},
	{ExitPending, "pending", "approval wait: the user has not decided yet; wait again or check later"},
	{ExitRevise, "revise", "draft check: a should-level rule failed; revise and check again"},
	{ExitUnjudged, "unjudged", "draft check: rules pass, tone still to judge; have a subagent run judge_prompt"},
	{ExitBlocked, "blocked", "draft check: a must-level rule failed; stop and tell the human"},
	{ExitRemoteUnreachable, "remote_unreachable", "hub unreachable; retry when the network is available"},
	{ExitRemoteUnauthorized, "remote_unauthorized", "client revoked or unknown; pair again"},
	{ExitRemoteBadServerKey, "remote_bad_server_key", "hub key or response authentication failed"},
	{ExitRemoteVersionMismatch, "remote_version_mismatch", "client and hub remote protocols differ"},
}
