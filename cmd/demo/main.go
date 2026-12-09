package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/simoouahbiGHALINOA/eco-gaming-analytics-engine/pkg/analyticsengine"
)

func main() {
	asOf := time.Date(2026, time.January, 10, 23, 59, 0, 0, time.UTC)
	report, err := analyticsengine.Analyze(analyticsengine.Input{
		AsOf: asOf,
		Sessions: []analyticsengine.Session{
			{ID: "session-1", PlayerID: "player-1", StartedAt: time.Date(2026, time.January, 1, 10, 0, 0, 0, time.UTC), EndedAt: time.Date(2026, time.January, 1, 11, 0, 0, 0, time.UTC)},
			{ID: "session-2", PlayerID: "player-1", StartedAt: time.Date(2026, time.January, 2, 10, 0, 0, 0, time.UTC), EndedAt: time.Date(2026, time.January, 2, 10, 45, 0, 0, time.UTC)},
		},
		Matches: []analyticsengine.MatchmakingRecord{
			{ID: "match-1", EnqueuedAt: time.Date(2026, time.January, 1, 10, 0, 0, 0, time.UTC), MatchedAt: time.Date(2026, time.January, 1, 10, 0, 12, 0, time.UTC), Players: 4},
			{ID: "match-2", EnqueuedAt: time.Date(2026, time.January, 2, 10, 0, 0, 0, time.UTC), MatchedAt: time.Date(2026, time.January, 2, 10, 0, 24, 0, time.UTC), Players: 4},
		},
		QueueSamples: []analyticsengine.QueueSample{
			{At: time.Date(2026, time.January, 1, 10, 0, 0, 0, time.UTC), WaitingPlayers: 18, ActiveMatches: 6},
			{At: time.Date(2026, time.January, 2, 10, 0, 0, 0, time.UTC), WaitingPlayers: 12, ActiveMatches: 8},
		},
		ServerSamples: []analyticsengine.ServerSample{
			{ServerID: "eu-west-1", At: time.Date(2026, time.January, 1, 10, 0, 0, 0, time.UTC), ConnectedPlayers: 72, Capacity: 100, CPUPercent: 68, MemoryPercent: 71},
			{ServerID: "eu-west-1", At: time.Date(2026, time.January, 2, 10, 0, 0, 0, time.UTC), ConnectedPlayers: 84, Capacity: 100, CPUPercent: 76, MemoryPercent: 79},
		},
	})
	if err != nil {
		log.Fatal(err)
	}
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(report); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
