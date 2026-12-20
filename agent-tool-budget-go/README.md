# Agent tool budget lab

A dependency-free Go simulation of one operational question: can one flaky tool consume all the retries before a workflow finishes? The demo gives every step a first attempt and shares **two extra attempts** across steps.

Run these from this directory:

```sh
go run .
go test -race ./...
go vet ./...
```

The lookup retries once and succeeds. Ranking uses the final retry and still fails. Verification never starts. Parent deadlines constrain each step; permanent errors don't spend retry budget.

This is a synthetic, sequential read-only tool simulation, not a framework or production benchmark. Context cancellation is cooperative: real tools must honor the context. Real deployments also need backoff and jitter, concurrency coordination, and safe handling of unknown outcomes for tools that write to external systems. Don't blindly retry writes. No network calls or credentials are used.
