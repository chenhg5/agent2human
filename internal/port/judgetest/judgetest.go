// Package judgetest is the contract every port.Judge implementation runs:
// judgetest.Run(t, impl, setup), where setup starts a fake for one
// behaviour (a mock server, a script) and returns the configuration that
// reaches it.
package judgetest

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/chenhg5/agent2human/internal/port"
)

// Key is the API key the contract configures; it must never appear in an
// error.
const Key = "sk-test-SECRET-key-0123456789"

// Behaviour is what the fake does: answer with Answers, fail, or hang
// (until the request is cancelled or a second passes).
type Behaviour struct {
	Answers []port.JudgeAnswer
	Fail    bool
	Slow    bool
}

// Setup starts a fake for b and returns the configuration (APIKey set to
// Key) that reaches it and a function that tells how many attempts the
// fake saw; it cleans up with t.Cleanup.
type Setup func(t *testing.T, b Behaviour) (port.JudgeConfig, func() int)

// Request is the request the contract sends.
var Request = port.JudgeRequest{Lang: "zh", Draft: "张总，接口延期到周四。",
	Recipients: []port.JudgeRecipient{{Address: "张总", Relation: "老板"}},
	Questions:  []port.JudgeQuestion{{ID: "no_insults", Question: "草稿是否没有贬低任何人？", Strength: "must"}, {ID: "conclusion_first", Question: "是否先说结论？", Strength: "should"}}}

func ptr(b bool) *bool { return &b }

// Run checks one judge.
func Run(t *testing.T, j port.Judge, setup Setup) {
	t.Helper()
	call := func(cfg port.JudgeConfig, timeout time.Duration) ([]port.JudgeAnswer, error, time.Duration) {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		start := time.Now()
		a, err := j.Judge(ctx, cfg, Request)
		return a, err, time.Since(start)
	}
	// A failing answer quotes the draft: the words the fake gave, or the
	// sentence holding them (judges that pick a sentence).
	t.Run("answers", func(t *testing.T) {
		want := []port.JudgeAnswer{{ID: "no_insults", OK: ptr(true), Reason: "没有"}, {ID: "conclusion_first", OK: ptr(false), Quote: "接口延期到周四", Reason: "先说了结论"}}
		cfg, _ := setup(t, Behaviour{Answers: want})
		got, err, _ := call(cfg, 5*time.Second)
		if err != nil || len(got) != 2 || got[0].ID != "no_insults" || got[0].OK == nil || !*got[0].OK || got[1].OK == nil || *got[1].OK ||
			!strings.Contains(got[1].Quote, "接口延期到周四") || !strings.Contains(Request.Draft, got[1].Quote) {
			t.Fatalf("got %+v, %v", got, err)
		}
	})
	t.Run("cannot judge", func(t *testing.T) {
		cfg, _ := setup(t, Behaviour{Answers: []port.JudgeAnswer{{ID: "no_insults", Reason: "看不出来"}}})
		got, err, _ := call(cfg, 5*time.Second)
		if err != nil || len(got) != 1 || got[0].OK != nil {
			t.Fatalf("got %+v, %v", got, err)
		}
	})
	t.Run("failure, once, without the key", func(t *testing.T) {
		cfg, calls := setup(t, Behaviour{Fail: true})
		_, err, _ := call(cfg, 5*time.Second)
		if err == nil || strings.Contains(err.Error(), Key) || calls() != 1 {
			t.Fatalf("err %v after %d attempts", err, calls())
		}
	})
	t.Run("gives up at the deadline", func(t *testing.T) {
		cfg, _ := setup(t, Behaviour{Slow: true})
		_, err, took := call(cfg, 300*time.Millisecond)
		if err == nil || strings.Contains(err.Error(), Key) || took > 2*time.Second {
			t.Fatalf("err %v after %s", err, took)
		}
	})
}
