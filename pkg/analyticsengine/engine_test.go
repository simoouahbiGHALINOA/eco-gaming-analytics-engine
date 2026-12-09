package analyticsengine

import (
	"errors"
	"math"
	"testing"
	"time"
)

func TestExecuteOrdersAndDeduplicatesCommands(t *testing.T) {
	result, err := Execute([]Command{
		{ID: "one", Action: "game-event", Priority: 2},
		{ID: "two", Action: "game-event", Priority: 5},
		{ID: "one", Action: "game-event", Priority: 9},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Accepted) != 2 || result.Accepted[0].ID != "two" {
		t.Fatalf("unexpected accepted commands: %#v", result.Accepted)
	}
	if len(result.Rejected) != 1 {
		t.Fatalf("unexpected rejected commands: %#v", result.Rejected)
	}
}

func TestExecuteRejectsInvalidCommands(t *testing.T) {
	_, err := Execute([]Command{{ID: "", Action: "game-event"}})
	if !errors.Is(err, ErrInvalidCommand) {
		t.Fatalf("Execute() error = %v, want invalid command", err)
	}
}

func TestAnalyzeComputesGamingMetricsAndTrends(t *testing.T) {
	asOf := at("2026-01-10T23:00:00Z")
	report, err := Analyze(Input{
		AsOf: asOf,
		Sessions: []Session{
			{ID: "s1", PlayerID: "p1", StartedAt: at("2026-01-01T10:00:00Z"), EndedAt: at("2026-01-01T11:00:00Z")},
			{ID: "s2", PlayerID: "p1", StartedAt: at("2026-01-02T10:00:00Z"), EndedAt: at("2026-01-02T10:30:00Z")},
			{ID: "s3", PlayerID: "p2", StartedAt: at("2026-01-01T12:00:00Z"), EndedAt: at("2026-01-01T13:00:00Z")},
			{ID: "s4", PlayerID: "p3", StartedAt: at("2026-01-09T12:00:00Z"), EndedAt: at("2026-01-09T13:00:00Z")},
		},
		Matches: []MatchmakingRecord{
			{ID: "m1", EnqueuedAt: at("2026-01-01T10:00:00Z"), MatchedAt: at("2026-01-01T10:00:10Z"), Players: 4},
			{ID: "m2", EnqueuedAt: at("2026-01-02T10:00:00Z"), MatchedAt: at("2026-01-02T10:00:30Z"), Players: 4},
		},
		QueueSamples: []QueueSample{
			{At: at("2026-01-01T10:00:00Z"), WaitingPlayers: 10, ActiveMatches: 2},
			{At: at("2026-01-02T10:00:00Z"), WaitingPlayers: 20, ActiveMatches: 4},
		},
		ServerSamples: []ServerSample{
			{ServerID: "server-a", At: at("2026-01-01T10:00:00Z"), ConnectedPlayers: 5, Capacity: 10, CPUPercent: 50, MemoryPercent: 40},
			{ServerID: "server-b", At: at("2026-01-02T10:00:00Z"), ConnectedPlayers: 8, Capacity: 10, CPUPercent: 80, MemoryPercent: 60},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	if report.Sessions.Count != 4 || report.Sessions.UniquePlayers != 3 ||
		report.Sessions.TotalPlaytime != 210*time.Minute || report.Sessions.AverageSession != 52*time.Minute+30*time.Second {
		t.Errorf("unexpected session metrics: %+v", report.Sessions)
	}
	if report.Matchmaking.Matches != 2 || report.Matchmaking.AverageWait != 20*time.Second ||
		report.Matchmaking.P95Wait != 30*time.Second || report.Matchmaking.AveragePlayers != 4 {
		t.Errorf("unexpected matchmaking metrics: %+v", report.Matchmaking)
	}
	if len(report.Retention) != 2 || report.Retention[0].Date != "2026-01-01" ||
		report.Retention[0].Players != 2 || !report.Retention[0].Day1Eligible ||
		report.Retention[0].Day1Retained != 1 || report.Retention[0].Day1Rate != 50 ||
		!report.Retention[0].Day7Eligible || report.Retention[0].Day7Retained != 0 {
		t.Errorf("unexpected retention cohorts: %+v", report.Retention)
	}
	if report.Retention[1].Date != "2026-01-09" || report.Retention[1].Day1Eligible ||
		report.Retention[1].Day7Eligible {
		t.Errorf("recent cohort eligibility is incorrect: %+v", report.Retention[1])
	}
	if report.Queue.Samples != 2 || report.Queue.AverageWaitingPlayers != 15 ||
		report.Queue.PeakWaitingPlayers != 20 || report.Queue.AverageActiveMatches != 3 {
		t.Errorf("unexpected queue metrics: %+v", report.Queue)
	}
	if report.Servers.Samples != 2 || report.Servers.Servers != 2 ||
		report.Servers.PlayerUtilizationPercent != 65 ||
		report.Servers.AverageCPUPercent != 65 || report.Servers.AverageMemoryPercent != 50 {
		t.Errorf("unexpected server metrics: %+v", report.Servers)
	}
	if len(report.Trends) != 5 {
		t.Fatalf("got %d trend metrics, want 5: %+v", len(report.Trends), report.Trends)
	}
	if report.Trends[0].Name != "sessions_per_day" || report.Trends[0].PreviousDate != "2026-01-02" ||
		report.Trends[0].CurrentDate != "2026-01-09" || !report.Trends[0].HasPercentChange ||
		report.Trends[0].PercentChange != 0 {
		t.Errorf("unexpected session trend: %+v", report.Trends[0])
	}
}

func TestAnalyzeRejectsInvalidAndOutOfBoundsInputs(t *testing.T) {
	asOf := at("2026-01-10T00:00:00Z")
	tests := []struct {
		name  string
		input Input
	}{
		{
			name: "missing as of",
		},
		{
			name: "future session",
			input: Input{AsOf: asOf, Sessions: []Session{
				{ID: "s", PlayerID: "p", StartedAt: at("2026-01-11T00:00:00Z"), EndedAt: at("2026-01-11T00:01:00Z")},
			}},
		},
		{
			name: "session too long",
			input: Input{AsOf: asOf, Sessions: []Session{
				{ID: "s", PlayerID: "p", StartedAt: at("2026-01-08T00:00:00Z"), EndedAt: at("2026-01-09T01:00:00Z")},
			}},
		},
		{
			name: "duplicate session",
			input: Input{AsOf: asOf, Sessions: []Session{
				{ID: "s", PlayerID: "p", StartedAt: at("2026-01-08T00:00:00Z"), EndedAt: at("2026-01-08T00:01:00Z")},
				{ID: "s", PlayerID: "p", StartedAt: at("2026-01-08T01:00:00Z"), EndedAt: at("2026-01-08T01:01:00Z")},
			}},
		},
		{
			name: "match with fewer than two players",
			input: Input{AsOf: asOf, Matches: []MatchmakingRecord{
				{ID: "m", EnqueuedAt: at("2026-01-08T00:00:00Z"), MatchedAt: at("2026-01-08T00:01:00Z"), Players: 1},
			}},
		},
		{
			name: "negative queue length",
			input: Input{AsOf: asOf, QueueSamples: []QueueSample{
				{At: at("2026-01-08T00:00:00Z"), WaitingPlayers: -1},
			}},
		},
		{
			name: "server players above capacity",
			input: Input{AsOf: asOf, ServerSamples: []ServerSample{
				{ServerID: "server", At: at("2026-01-08T00:00:00Z"), ConnectedPlayers: 11, Capacity: 10},
			}},
		},
		{
			name: "non-finite cpu",
			input: Input{AsOf: asOf, ServerSamples: []ServerSample{
				{ServerID: "server", At: at("2026-01-08T00:00:00Z"), Capacity: 10, CPUPercent: math.NaN()},
			}},
		},
		{
			name:  "record limit exceeded",
			input: Input{AsOf: asOf, QueueSamples: make([]QueueSample, MaxInputRecords+1)},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := Analyze(test.input)
			if !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("Analyze() error = %v, want ErrInvalidInput", err)
			}
		})
	}
}

func TestAnalyzeHandlesEmptyValidInput(t *testing.T) {
	report, err := Analyze(Input{AsOf: at("2026-01-10T00:00:00Z")})
	if err != nil {
		t.Fatal(err)
	}
	if report.Sessions.Count != 0 || report.Matchmaking.Matches != 0 || len(report.Retention) != 0 ||
		report.Queue.Samples != 0 || report.Servers.Samples != 0 || len(report.Trends) != 0 {
		t.Fatalf("expected empty metrics, got %+v", report)
	}
}

func TestAnalyzeOmitsPercentChangeFromZeroBaseline(t *testing.T) {
	report, err := Analyze(Input{
		AsOf: at("2026-01-04T00:00:00Z"),
		QueueSamples: []QueueSample{
			{At: at("2026-01-01T12:00:00Z"), WaitingPlayers: 0},
			{At: at("2026-01-02T12:00:00Z"), WaitingPlayers: 5},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Trends) != 1 || report.Trends[0].Name != "average_queue_waiting" {
		t.Fatalf("unexpected trends: %+v", report.Trends)
	}
	if report.Trends[0].PreviousValue != 0 || report.Trends[0].CurrentValue != 5 ||
		report.Trends[0].HasPercentChange {
		t.Fatalf("expected undefined percentage change from zero baseline: %+v", report.Trends[0])
	}
}

func at(value string) time.Time {
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		panic(err)
	}
	return parsed
}
