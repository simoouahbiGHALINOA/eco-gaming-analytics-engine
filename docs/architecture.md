# Architecture

## Processing model

`internal/analyticsengine.Analyze` is a deterministic, in-memory batch aggregator. A caller supplies one cutoff (`Input.AsOf`) and typed slices of session, matchmaking, queue, and server observations. The function validates every record before returning a report; it has no persistence, network, or mutable global state. The CLI in `cmd/demo` runs a fixed sample and serializes the report as JSON.

The maximum combined input is 50,000 records. IDs are bounded to 128 bytes. Sessions and matchmaking waits are limited to 24 hours, match sizes to 2–100, queue counts to one million, and server capacities to 100,000. Timestamps must be present, monotonic where applicable, and not later than `AsOf`. CPU/memory utilization must be finite values in `[0,100]`. Invalid inputs return an error matching `ErrInvalidInput`.

## Metric semantics

- Session totals use elapsed duration; unique players are distinct `PlayerID` values. Cohort dates and activity days are UTC calendar dates.
- Retention starts from each player's first session date. Day 1 and day 7 mean activity on that exact UTC date offset, not “within N days.” A cohort field is eligible only after its full date is covered by `AsOf`; its rate is retained players divided by the original cohort size.
- Matchmaking p95 uses nearest-rank (`ceil(0.95 × n)`) on wait durations. Average match duration and player counts are reported independently.
- Queue averages are sample-weighted arithmetic means; peaks are maxima across all input samples.
- Server player utilization is weighted by capacity across samples. CPU and memory percentages are arithmetic means per sample. The server count is the number of distinct IDs represented in the batch.
- Trends compare the last two dates with observations for each metric, which can differ between metrics. They are not forecasts. Percentage change is undefined when the previous value is zero and is marked absent in that case.

## Package layout

- `pkg/analyticsengine`: public input/report data shapes, validation, aggregation, retention, and trend calculations.
- `cmd/demo`: deterministic example and JSON output.
- `docs/index.html`: static GitHub Pages overview.
- `docs/chat.html`: repository chat interface.

No external service is required. Production ingestion, durable storage, event-time windows, and multi-region aggregation are outside this batch analytics package's scope.
