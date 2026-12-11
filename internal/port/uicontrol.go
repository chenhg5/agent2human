package port

// UIInfo describes the background workbench (a2h ui ensure, status, stop).
type UIInfo struct {
	Running     bool   `json:"running"`
	URL         string `json:"url,omitempty"`       // the page, without a sign-in token
	LoginURL    string `json:"login_url,omitempty"` // one-time sign-in link, valid 15 minutes
	PID         int    `json:"pid,omitempty"`
	Port        int    `json:"port,omitempty"`
	Started     bool   `json:"started"` // ensure started it (false: it was already running)
	StartedAt   string `json:"started_at,omitempty"`
	LastRequest string `json:"last_request,omitempty"`
	Waiting     int    `json:"waiting"` // drafts and people waiting for the user
}

// UIControl starts, finds and stops the background workbench of an
// A2H_HOME. Ensure returns a sign-in link to page (app.UIPages; "" for the
// start page), starting the workbench when it is not running.
type UIControl interface {
	Ensure(home, page string) (*UIInfo, error)
	Status(home string) (*UIInfo, error)
	Stop(home string) (*UIInfo, error)
}
