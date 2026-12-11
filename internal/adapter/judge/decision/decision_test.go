package decision

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chenhg5/agent2human/internal/port"
	"github.com/chenhg5/agent2human/internal/port/judgetest"
)

func TestContract(t *testing.T) {
	judgetest.Run(t, Judge{}, func(t *testing.T, b judgetest.Behaviour) (port.JudgeConfig, func() int) {
		var calls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			if b.Slow {
				select {
				case <-r.Context().Done():
				case <-time.After(time.Second):
				}
				return
			}
			if b.Fail {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			var in request
			json.NewDecoder(r.Body).Decode(&in)
			if r.Header.Get("Authorization") != "Bearer "+judgetest.Key || len(in.Decisions) != 2 || len(in.Decisions[0].Options) != 3 || in.Draft == "" {
				t.Errorf("request %+v", in)
			}
			var out []map[string]any
			for _, a := range b.Answers {
				choice := "cannot_judge"
				if a.OK != nil && *a.OK {
					choice = "yes"
				} else if a.OK != nil {
					choice = "no"
				}
				out = append(out, map[string]any{"id": a.ID, "choice": choice, "evidence": a.Quote, "reason": a.Reason})
			}
			json.NewEncoder(w).Encode(map[string]any{"decisions": out})
		}))
		t.Cleanup(srv.Close)
		return port.JudgeConfig{Type: "decision", Model: "decider-1", BaseURL: srv.URL, APIKey: judgetest.Key}, func() int { return int(calls.Load()) }
	})
}
