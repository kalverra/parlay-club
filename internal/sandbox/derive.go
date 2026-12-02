package sandbox

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"time"
)

// earlyLossLiveWindow is how long after kickoff a game is treated as in
// progress during the early-loss stage before aging into final.
const earlyLossLiveWindow = 4 * time.Hour

type derivedEventState int

const (
	derivedFinal derivedEventState = iota
	derivedScheduled
	derivedLive
)

// DeriveScoreboard builds a stage-appropriate ESPN scoreboard JSON payload
// deterministically from a real captured final ESPN scoreboard.
//
// For SundayComplete, it returns a byte-identical clone of finalJSON. For
// Morning, EarlyLoss, and AllClear, it preserves all top-level provider fields,
// teams, venues, broadcasts, and IDs while updating only event status, clock,
// scores, linescores, and winner flags relative to clock.
func DeriveScoreboard(finalJSON []byte, stage Stage, clock time.Time) ([]byte, error) {
	if !stage.Valid() {
		return nil, fmt.Errorf("derive scoreboard: unknown stage %q", stage)
	}
	if len(bytes.TrimSpace(finalJSON)) == 0 {
		return nil, errors.New("derive scoreboard: empty scoreboard payload")
	}
	if stage == SundayComplete {
		return bytes.Clone(finalJSON), nil
	}
	if (stage == EarlyLoss || stage == AllClear) && clock.IsZero() {
		return nil, fmt.Errorf("derive scoreboard: stage %s requires a non-zero clock", stage)
	}

	doc, err := decodeScoreboardMap(finalJSON)
	if err != nil {
		return nil, err
	}

	rawEvents, ok := doc["events"].([]any)
	if !ok {
		return nil, errors.New("derive scoreboard: missing or invalid events array")
	}

	for i, rawEvent := range rawEvents {
		event, ok := rawEvent.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("derive scoreboard: event %d is not an object", i)
		}

		target, err := targetStateForEvent(event, stage, clock)
		if err != nil {
			return nil, fmt.Errorf("derive scoreboard: event %d: %w", i, err)
		}
		if target == derivedFinal {
			continue
		}

		if err := applyDerivedState(event, target); err != nil {
			return nil, fmt.Errorf("derive scoreboard: event %d: %w", i, err)
		}
	}

	out, err := json.Marshal(doc)
	if err != nil {
		return nil, fmt.Errorf("derive scoreboard: marshal: %w", err)
	}
	return out, nil
}

func decodeScoreboardMap(raw []byte) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()

	var doc map[string]any
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("derive scoreboard: decode: %w", err)
	}
	return doc, nil
}

func targetStateForEvent(event map[string]any, stage Stage, clock time.Time) (derivedEventState, error) {
	if stage == Morning {
		return derivedScheduled, nil
	}

	dateStr, _ := event["date"].(string)
	kickoff, err := parseESPNTimestamp(dateStr)
	if err != nil {
		return derivedFinal, fmt.Errorf("parse date %q: %w", dateStr, err)
	}

	switch stage {
	case EarlyLoss:
		if kickoff.After(clock) {
			return derivedScheduled, nil
		}
		if clock.Sub(kickoff) < earlyLossLiveWindow {
			return derivedLive, nil
		}
		return derivedFinal, nil
	case AllClear:
		if kickoff.After(clock) {
			return derivedScheduled, nil
		}
		return derivedFinal, nil
	default:
		return derivedFinal, nil
	}
}

func parseESPNTimestamp(raw string) (time.Time, error) {
	if parsed, err := time.Parse(time.RFC3339, raw); err == nil {
		return parsed.UTC(), nil
	}
	parsed, err := time.Parse("2006-01-02T15:04Z07:00", raw)
	if err != nil {
		return time.Time{}, err
	}
	return parsed.UTC(), nil
}

func applyDerivedState(event map[string]any, target derivedEventState) error {
	status := statusPayload(target)
	event["status"] = status

	rawComps, ok := event["competitions"].([]any)
	if !ok || len(rawComps) == 0 {
		return errors.New("missing competitions")
	}

	for _, rawComp := range rawComps {
		comp, ok := rawComp.(map[string]any)
		if !ok {
			return errors.New("competition is not an object")
		}
		if _, hasStatus := comp["status"]; hasStatus {
			comp["status"] = statusPayload(target)
		}

		rawCompetitors, ok := comp["competitors"].([]any)
		if !ok {
			return errors.New("missing competitors")
		}
		for _, rawCompetitor := range rawCompetitors {
			competitor, ok := rawCompetitor.(map[string]any)
			if !ok {
				return errors.New("competitor is not an object")
			}
			updateCompetitorForState(competitor, target)
		}
	}
	return nil
}

func statusPayload(target derivedEventState) map[string]any {
	switch target {
	case derivedScheduled:
		return map[string]any{
			"clock":        0.0,
			"displayClock": "0:00",
			"period":       0,
			"type": map[string]any{
				"id":          "1",
				"name":        "STATUS_SCHEDULED",
				"state":       "pre",
				"completed":   false,
				"description": "Scheduled",
				"detail":      "Scheduled",
				"shortDetail": "Scheduled",
			},
		}
	case derivedLive:
		return map[string]any{
			"clock":        252.0,
			"displayClock": "4:12",
			"period":       3,
			"type": map[string]any{
				"id":          "2",
				"name":        "STATUS_IN_PROGRESS",
				"state":       "in",
				"completed":   false,
				"description": "In Progress",
				"detail":      "4:12 - 3rd Quarter",
				"shortDetail": "4:12 - 3rd",
			},
		}
	default:
		return nil
	}
}

func updateCompetitorForState(competitor map[string]any, target derivedEventState) {
	delete(competitor, "winner")

	if target == derivedScheduled {
		competitor["score"] = "0"
		delete(competitor, "linescores")
		return
	}

	const liveQuarter = 3
	partialScore, partialLinescores := sumLinescoresThroughPeriod(competitor["linescores"], liveQuarter)
	competitor["score"] = strconv.Itoa(partialScore)
	if len(partialLinescores) > 0 {
		competitor["linescores"] = partialLinescores
	} else {
		delete(competitor, "linescores")
	}
}

func sumLinescoresThroughPeriod(raw any, maxPeriod int) (int, []any) {
	items, ok := raw.([]any)
	if !ok || len(items) == 0 {
		return 0, nil
	}

	total := 0
	kept := make([]any, 0, len(items))
	for idx, item := range items {
		entry, ok := item.(map[string]any)
		if !ok {
			continue
		}
		period, ok := numberToInt(entry["period"])
		if !ok {
			period = idx + 1
		}
		if period > maxPeriod {
			continue
		}
		pts, _ := numberToInt(entry["value"])
		total += pts
		kept = append(kept, entry)
	}
	return total, kept
}

func numberToInt(v any) (int, bool) {
	switch n := v.(type) {
	case json.Number:
		if i, err := n.Int64(); err == nil {
			return int(i), true
		}
		if f, err := n.Float64(); err == nil {
			return int(math.Round(f)), true
		}
		return 0, false
	case float64:
		return int(math.Round(n)), true
	case int:
		return n, true
	case int64:
		return int(n), true
	default:
		return 0, false
	}
}
