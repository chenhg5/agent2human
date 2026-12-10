package resolve

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

const quietHoursPath = "timing.quiet_hours"
const minutesPerDay = 24 * 60

// KnobSource identifies one recipient's effective setting and its policy layer.
type KnobSource struct {
	From      string `json:"from"`
	Recipient string `json:"recipient"`
}

func combineQuietHours(to []Recipient, per []map[string]Knob) (Knob, string) {
	var first Knob
	var sources []KnobSource
	var blocked [minutesPerDay]bool
	differ := false
	for i, knobs := range per {
		knob, ok := knobs[quietHoursPath]
		if !ok {
			continue
		}
		if len(sources) == 0 {
			first = knob
			first.Recipient = to[i].ID
		}
		sources = append(sources, KnobSource{From: knob.From, Recipient: to[i].ID})
		differ = differ || knob.Value != first.Value
		// Policy validation guarantees a clock range in HH:MM-HH:MM form.
		start, end, _ := strings.Cut(knob.Value.(string), "-")
		firstMinute := clockMinute(start)
		duration := clockMinute(end) - firstMinute
		if duration <= 0 {
			duration += minutesPerDay
		}
		for offset := 0; offset < duration; offset++ {
			blocked[(firstMinute+offset)%minutesPerDay] = true
		}
	}
	if !differ {
		return first, ""
	}
	windows := quietWindows(blocked[:])
	note := "quiet hours merged across recipients as a union of clock times: " + windows
	return Knob{Value: windows, From: "merged", Sources: sources}, note
}

func clockMinute(text string) int {
	t, _ := time.Parse("15:04", text)
	return t.Hour()*60 + t.Minute()
}

// Traverse the clock from the first unblocked minute so a run that crosses
// midnight is emitted once. Sort the ranges by start for stable presentation.
func quietWindows(blocked []bool) string {
	firstFree := 0
	for firstFree < len(blocked) && blocked[firstFree] {
		firstFree++
	}
	if firstFree == len(blocked) {
		return "00:00-24:00"
	}
	var windows []string
	start := -1
	for offset := 1; offset <= len(blocked); offset++ {
		i := (firstFree + offset) % len(blocked)
		switch {
		case blocked[i] && start < 0:
			start = i
		case !blocked[i] && start >= 0:
			windows = append(windows, fmt.Sprintf("%02d:%02d-%02d:%02d", start/60, start%60, i/60, i%60))
			start = -1
		}
	}
	sort.Strings(windows)
	return strings.Join(windows, ", ")
}
