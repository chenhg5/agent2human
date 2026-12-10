package httpsfetch

import (
	"net/http"
	"testing"

	"github.com/chenhg5/agent2human/internal/port"
	"github.com/chenhg5/agent2human/internal/port/fetchtest"
)

func TestContract(t *testing.T) {
	fetchtest.Run(t, func(c *http.Client) port.Fetcher { return Fetcher{Client: c} })
}
