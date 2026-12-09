# ECO Gaming Analytics Engine

A dependency-free Go library and CLI demo for reproducible game-operations analytics. It aggregates gameplay sessions, matchmaking waits, player retention, matchmaking queues, game-server utilization, and daily trends from bounded batches of validated records.

## Metrics

- **Sessions:** session count, distinct players, total playtime, and average session duration.
- **Matchmaking:** match count, average and nearest-rank p95 wait, and average players per match.
- **Retention:** UTC-day cohorts with exact day-1/day-7 returns. A retention window is reported only when it is observable by `AsOf`.
- **Queues:** sample-average waiting players and active matches, plus peak waiting players.
- **Servers:** distinct server count, player-capacity-weighted utilization, and average CPU/memory utilization.
- **Trends:** latest two observed days for sessions, matches, queue size, server player utilization, and matchmaking wait. Percent change is omitted when the prior value is zero.

## Run the demo

```powershell
go run ./cmd/demo
```

The demo prints a deterministic JSON report (Go durations are encoded as nanoseconds); it requires no database, network service, or credentials.

## Use the library

```go
import (
    "time"

    "github.com/simoouahbiGHALINOA/eco-gaming-analytics-engine/pkg/analyticsengine"
)

func analyze() error {
    report, err := analyticsengine.Analyze(analyticsengine.Input{
        AsOf: time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC),
        Sessions: []analyticsengine.Session{
            {
                ID: "session-1", PlayerID: "player-1",
                StartedAt: time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC),
                EndedAt:   time.Date(2026, 1, 1, 11, 0, 0, 0, time.UTC),
            },
        },
    })
    if err != nil {
        return err
    }
    _ = report.Sessions.AverageSession
    return nil
}
```

Inputs share one `AsOf` cutoff and are limited to 50,000 total records. Identifiers are at most 128 bytes; session durations and matchmaking waits cannot exceed 24 hours; match sizes are 2–100 players; queue counts are capped at one million; and server capacity is capped at 100,000. Invalid or future records return an error wrapping `analyticsengine.ErrInvalidInput`.

## Validate

```powershell
gofmt -w .
go vet ./...
go test ./...
go build ./...
go run ./cmd/demo
```

## Documentation

- [Architecture and metric definitions](docs/architecture.md)
- [Project overview](https://simoouahbighalinoa.github.io/eco-gaming-analytics-engine/)
- [Chat interface](docs/chat.html)
