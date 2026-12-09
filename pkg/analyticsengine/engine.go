package analyticsengine

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

const (
	MaxInputRecords = 50000
	MaxIdentifier   = 128
	MaxQueueValue   = 1000000
	MaxCapacity     = 100000
)

var (
	ErrInvalidCommand = errors.New("command id and action are required")
	ErrInvalidInput   = errors.New("invalid analytics input")
)

type Command struct {
	ID       string
	Action   string
	Priority int
}

type Result struct {
	Accepted []Command
	Rejected []Command
}

func Execute(commands []Command) (Result, error) {
	result := Result{}
	seen := make(map[string]bool)
	for _, command := range commands {
		if command.ID == "" || command.Action == "" {
			return Result{}, ErrInvalidCommand
		}
		if seen[command.ID] {
			result.Rejected = append(result.Rejected, command)
			continue
		}
		seen[command.ID] = true
		result.Accepted = append(result.Accepted, command)
	}
	sort.SliceStable(result.Accepted, func(i, j int) bool {
		if result.Accepted[i].Priority == result.Accepted[j].Priority {
			return result.Accepted[i].ID < result.Accepted[j].ID
		}
		return result.Accepted[i].Priority > result.Accepted[j].Priority
	})
	return result, nil
}

type Session struct {
	ID        string
	PlayerID  string
	StartedAt time.Time
	EndedAt   time.Time
}

type MatchmakingRecord struct {
	ID         string
	EnqueuedAt time.Time
	MatchedAt  time.Time
	Players    int
}

type QueueSample struct {
	At             time.Time
	WaitingPlayers int
	ActiveMatches  int
}

type ServerSample struct {
	ServerID         string
	At               time.Time
	ConnectedPlayers int
	Capacity         int
	CPUPercent       float64
	MemoryPercent    float64
}

type Input struct {
	AsOf          time.Time
	Sessions      []Session
	Matches       []MatchmakingRecord
	QueueSamples  []QueueSample
	ServerSamples []ServerSample
}

type SessionMetrics struct {
	Count          int
	UniquePlayers  int
	TotalPlaytime  time.Duration
	AverageSession time.Duration
}

type MatchmakingMetrics struct {
	Matches        int
	AverageWait    time.Duration
	P95Wait        time.Duration
	AveragePlayers float64
}

type RetentionCohort struct {
	Date         string
	Players      int
	Day1Eligible bool
	Day1Retained int
	Day1Rate     float64
	Day7Eligible bool
	Day7Retained int
	Day7Rate     float64
}

type QueueMetrics struct {
	Samples               int
	AverageWaitingPlayers float64
	PeakWaitingPlayers    int
	AverageActiveMatches  float64
}

type ServerMetrics struct {
	Samples                  int
	Servers                  int
	PlayerUtilizationPercent float64
	AverageCPUPercent        float64
	AverageMemoryPercent     float64
}

type TrendMetric struct {
	Name             string
	PreviousDate     string
	CurrentDate      string
	PreviousValue    float64
	CurrentValue     float64
	PercentChange    float64
	HasPercentChange bool
}

type Report struct {
	AsOf        time.Time
	Sessions    SessionMetrics
	Matchmaking MatchmakingMetrics
	Retention   []RetentionCohort
	Queue       QueueMetrics
	Servers     ServerMetrics
	Trends      []TrendMetric
}

type dayMetrics struct {
	sessions          float64
	matches           float64
	matchWaitTotal    float64
	matchWaitCount    int
	queueWaitingTotal float64
	queueSamples      int
	playerUtilTotal   float64
	serverSamples     int
}

func Analyze(input Input) (Report, error) {
	report := Report{AsOf: input.AsOf.UTC()}
	if input.AsOf.IsZero() {
		return Report{}, invalid("as_of must be set")
	}
	recordCount := len(input.Sessions) + len(input.Matches) + len(input.QueueSamples) + len(input.ServerSamples)
	if recordCount > MaxInputRecords {
		return Report{}, invalid("record count exceeds %d", MaxInputRecords)
	}
	asOf := input.AsOf.UTC()
	asOfDate := utcDate(asOf)
	daily := make(map[string]*dayMetrics)
	getDay := func(at time.Time) *dayMetrics {
		date := utcDate(at)
		if daily[date] == nil {
			daily[date] = &dayMetrics{}
		}
		return daily[date]
	}

	playerDays := make(map[string]map[string]struct{})
	sessionIDs := make(map[string]struct{}, len(input.Sessions))
	playerIDs := make(map[string]struct{})
	for _, session := range input.Sessions {
		if !validIdentifier(session.ID) || !validIdentifier(session.PlayerID) {
			return Report{}, invalid("session id and player id must be non-empty and at most %d characters", MaxIdentifier)
		}
		if _, exists := sessionIDs[session.ID]; exists {
			return Report{}, invalid("duplicate session id %q", session.ID)
		}
		sessionIDs[session.ID] = struct{}{}
		if session.StartedAt.IsZero() || session.EndedAt.IsZero() || session.EndedAt.Before(session.StartedAt) {
			return Report{}, invalid("session %q must have valid start and end times", session.ID)
		}
		started, ended := session.StartedAt.UTC(), session.EndedAt.UTC()
		if started.After(asOf) || ended.After(asOf) {
			return Report{}, invalid("session %q is after as_of", session.ID)
		}
		duration := ended.Sub(started)
		if duration > 24*time.Hour {
			return Report{}, invalid("session %q exceeds the 24-hour duration limit", session.ID)
		}
		report.Sessions.Count++
		report.Sessions.TotalPlaytime += duration
		playerIDs[session.PlayerID] = struct{}{}
		startDate := utcDate(started)
		if playerDays[session.PlayerID] == nil {
			playerDays[session.PlayerID] = make(map[string]struct{})
		}
		playerDays[session.PlayerID][startDate] = struct{}{}
		getDay(started).sessions++
	}
	report.Sessions.UniquePlayers = len(playerIDs)
	if report.Sessions.Count > 0 {
		report.Sessions.AverageSession = report.Sessions.TotalPlaytime / time.Duration(report.Sessions.Count)
	}
	report.Retention = calculateRetention(playerDays, asOfDate)

	matchIDs := make(map[string]struct{}, len(input.Matches))
	waits := make([]time.Duration, 0, len(input.Matches))
	var totalMatchPlayers int
	for _, match := range input.Matches {
		if !validIdentifier(match.ID) {
			return Report{}, invalid("match id must be non-empty and at most %d characters", MaxIdentifier)
		}
		if _, exists := matchIDs[match.ID]; exists {
			return Report{}, invalid("duplicate match id %q", match.ID)
		}
		matchIDs[match.ID] = struct{}{}
		if match.EnqueuedAt.IsZero() || match.MatchedAt.IsZero() || match.MatchedAt.Before(match.EnqueuedAt) {
			return Report{}, invalid("match %q must have valid enqueue and match times", match.ID)
		}
		enqueued, matched := match.EnqueuedAt.UTC(), match.MatchedAt.UTC()
		if enqueued.After(asOf) || matched.After(asOf) {
			return Report{}, invalid("match %q is after as_of", match.ID)
		}
		wait := matched.Sub(enqueued)
		if wait > 24*time.Hour {
			return Report{}, invalid("match %q exceeds the 24-hour wait limit", match.ID)
		}
		if match.Players < 2 || match.Players > 100 {
			return Report{}, invalid("match %q players must be between 2 and 100", match.ID)
		}
		waits = append(waits, wait)
		totalMatchPlayers += match.Players
		report.Matchmaking.Matches++
		day := getDay(matched)
		day.matches++
		day.matchWaitTotal += float64(wait)
		day.matchWaitCount++
	}
	if len(waits) > 0 {
		var totalWait time.Duration
		for _, wait := range waits {
			totalWait += wait
		}
		report.Matchmaking.AverageWait = totalWait / time.Duration(len(waits))
		report.Matchmaking.AveragePlayers = float64(totalMatchPlayers) / float64(len(waits))
		sort.Slice(waits, func(i, j int) bool { return waits[i] < waits[j] })
		report.Matchmaking.P95Wait = waits[int(math.Ceil(float64(len(waits))*0.95))-1]
	}

	var queueWaitTotal, activeMatchTotal float64
	for _, sample := range input.QueueSamples {
		if sample.At.IsZero() || sample.At.UTC().After(asOf) {
			return Report{}, invalid("queue sample time must be set and not after as_of")
		}
		if sample.WaitingPlayers < 0 || sample.WaitingPlayers > MaxQueueValue ||
			sample.ActiveMatches < 0 || sample.ActiveMatches > MaxQueueValue {
			return Report{}, invalid("queue sample values must be between 0 and %d", MaxQueueValue)
		}
		report.Queue.Samples++
		queueWaitTotal += float64(sample.WaitingPlayers)
		activeMatchTotal += float64(sample.ActiveMatches)
		if sample.WaitingPlayers > report.Queue.PeakWaitingPlayers {
			report.Queue.PeakWaitingPlayers = sample.WaitingPlayers
		}
		day := getDay(sample.At)
		day.queueWaitingTotal += float64(sample.WaitingPlayers)
		day.queueSamples++
	}
	if report.Queue.Samples > 0 {
		report.Queue.AverageWaitingPlayers = queueWaitTotal / float64(report.Queue.Samples)
		report.Queue.AverageActiveMatches = activeMatchTotal / float64(report.Queue.Samples)
	}

	serverIDs := make(map[string]struct{})
	var playerCapacityTotal int64
	var serverCapacityTotal int64
	var cpuTotal, memoryTotal float64
	for _, sample := range input.ServerSamples {
		if !validIdentifier(sample.ServerID) {
			return Report{}, invalid("server id must be non-empty and at most %d characters", MaxIdentifier)
		}
		if sample.At.IsZero() || sample.At.UTC().After(asOf) {
			return Report{}, invalid("server sample time must be set and not after as_of")
		}
		if sample.Capacity < 1 || sample.Capacity > MaxCapacity ||
			sample.ConnectedPlayers < 0 || sample.ConnectedPlayers > sample.Capacity {
			return Report{}, invalid("server players must be between 0 and capacity, with capacity at most %d", MaxCapacity)
		}
		if !finitePercent(sample.CPUPercent) || !finitePercent(sample.MemoryPercent) {
			return Report{}, invalid("server CPU and memory percentages must be finite values from 0 to 100")
		}
		serverIDs[sample.ServerID] = struct{}{}
		report.Servers.Samples++
		playerCapacityTotal += int64(sample.ConnectedPlayers)
		serverCapacityTotal += int64(sample.Capacity)
		cpuTotal += sample.CPUPercent
		memoryTotal += sample.MemoryPercent
		day := getDay(sample.At)
		day.playerUtilTotal += float64(sample.ConnectedPlayers) / float64(sample.Capacity) * 100
		day.serverSamples++
	}
	report.Servers.Servers = len(serverIDs)
	if report.Servers.Samples > 0 {
		report.Servers.AverageCPUPercent = cpuTotal / float64(report.Servers.Samples)
		report.Servers.AverageMemoryPercent = memoryTotal / float64(report.Servers.Samples)
		report.Servers.PlayerUtilizationPercent = float64(playerCapacityTotal) / float64(serverCapacityTotal) * 100
	}

	report.Trends = calculateTrends(daily)
	return report, nil
}

func calculateRetention(playerDays map[string]map[string]struct{}, asOfDate string) []RetentionCohort {
	cohorts := make(map[string]*RetentionCohort)
	for _, days := range playerDays {
		var first string
		for date := range days {
			if first == "" || date < first {
				first = date
			}
		}
		cohort := cohorts[first]
		if cohort == nil {
			cohort = &RetentionCohort{Date: first}
			cohorts[first] = cohort
		}
		cohort.Players++
		if dateAfter(first, 1) < asOfDate {
			cohort.Day1Eligible = true
			if _, returned := days[dateAfter(first, 1)]; returned {
				cohort.Day1Retained++
			}
		}
		if dateAfter(first, 7) < asOfDate {
			cohort.Day7Eligible = true
			if _, returned := days[dateAfter(first, 7)]; returned {
				cohort.Day7Retained++
			}
		}
	}
	result := make([]RetentionCohort, 0, len(cohorts))
	for _, cohort := range cohorts {
		if cohort.Day1Eligible {
			cohort.Day1Rate = float64(cohort.Day1Retained) / float64(cohort.Players) * 100
		}
		if cohort.Day7Eligible {
			cohort.Day7Rate = float64(cohort.Day7Retained) / float64(cohort.Players) * 100
		}
		result = append(result, *cohort)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Date < result[j].Date })
	return result
}

func calculateTrends(daily map[string]*dayMetrics) []TrendMetric {
	dates := make([]string, 0, len(daily))
	for date := range daily {
		dates = append(dates, date)
	}
	sort.Strings(dates)
	trends := make([]TrendMetric, 0, 5)
	for _, series := range []struct {
		name  string
		value func(*dayMetrics) (float64, bool)
	}{
		{"sessions_per_day", func(day *dayMetrics) (float64, bool) { return day.sessions, day.sessions > 0 }},
		{"matches_per_day", func(day *dayMetrics) (float64, bool) { return day.matches, day.matches > 0 }},
		{"average_queue_waiting", func(day *dayMetrics) (float64, bool) {
			if day.queueSamples == 0 {
				return 0, false
			}
			return day.queueWaitingTotal / float64(day.queueSamples), true
		}},
		{"player_server_utilization_percent", func(day *dayMetrics) (float64, bool) {
			if day.serverSamples == 0 {
				return 0, false
			}
			return day.playerUtilTotal / float64(day.serverSamples), true
		}},
		{"average_matchmaking_wait_seconds", func(day *dayMetrics) (float64, bool) {
			if day.matchWaitCount == 0 {
				return 0, false
			}
			return day.matchWaitTotal / float64(day.matchWaitCount) / float64(time.Second), true
		}},
	} {
		var observed []struct {
			date  string
			value float64
		}
		for _, date := range dates {
			if value, ok := series.value(daily[date]); ok {
				observed = append(observed, struct {
					date  string
					value float64
				}{date, value})
			}
		}
		if len(observed) < 2 {
			continue
		}
		previous, current := observed[len(observed)-2], observed[len(observed)-1]
		trend := TrendMetric{
			Name: series.name, PreviousDate: previous.date, CurrentDate: current.date,
			PreviousValue: previous.value, CurrentValue: current.value,
		}
		if previous.value != 0 {
			trend.PercentChange = (current.value - previous.value) / previous.value * 100
			trend.HasPercentChange = true
		}
		trends = append(trends, trend)
	}
	return trends
}

func dateAfter(date string, days int) string {
	parsed, _ := time.Parse("2006-01-02", date)
	return parsed.AddDate(0, 0, days).Format("2006-01-02")
}

func utcDate(at time.Time) string {
	return at.UTC().Format("2006-01-02")
}

func validIdentifier(value string) bool {
	return strings.TrimSpace(value) != "" && len(value) <= MaxIdentifier
}

func finitePercent(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0) && value >= 0 && value <= 100
}

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidInput, fmt.Sprintf(format, args...))
}
