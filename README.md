# Reliability Field Labs

Two small runnable examples of failures that can happen after a system ships. Both use synthetic workloads and only standard libraries.

## 01 · Go: A timeout does not free capacity

A slow dependency can outlive the caller's deadline. If an admission slot is released when the caller stops waiting rather than when the work actually returns, new requests can pile onto the same dependency.

This gate makes three choices explicit:

1. **No hidden queue.** Reject immediately when all slots are in use.
2. **Propagate a deadline.** The dependency receives the shorter of its own budget and the caller's existing deadline.
3. **Release capacity when work exits.** A callback that ignores cancellation still occupies its slot. The gate does not pretend it can forcibly stop a goroutine.

Use `errors.Is(err, gate.ErrSaturated)` to distinguish overload from a timeout or an upstream error. The gate is local to a process: it does not implement fairness, rate limits, retries, or a distributed concurrency limit.

```sh
go test -race -count=10 ./...
go vet ./...
```

See [implementation](gate.go) and [tests](gate_test.go). The tests hold a worker at a synchronization point after the deadline to prove the slot remains occupied. The [Go cancellation guide](https://go.dev/doc/database/cancel-operations) shows how to pass the context onward to a database call.

## 02 · Rust: Offset 13 finished first. Can we commit it?

Start with durable offset 10. If work for offsets 13 and 12 finishes before 11, persisting 13 would skip 11 after a restart. The tracker buffers 13 and 12; when 11 finishes, it advances directly to 13.

| Ack | Decision | Safe checkpoint |
|---|---|---|
| 13 | Buffered | 10 |
| 12 | Buffered | 10 |
| 11 | Advanced | 13 |

The window limits how far ahead acknowledgements can be buffered. Acknowledge only after the downstream effect succeeds; persist the checkpoint monotonically and make replays safe. Buffered acknowledgements are lost on restart, so this reference models **at-least-once**, not exactly-once processing. It handles one stream with dense offsets; it is not a broker adapter or a persistent store.

```sh
cargo test --offline
# Or, using only rustc:
rustc --edition=2021 --test replay_checkpoint.rs -o /tmp/replay-tests
/tmp/replay-tests
```

The [implementation and tests](replay_checkpoint.rs) cover duplicates, a staggered completion order, restart, bounded buffering, maximum offset, and all 24 permutations of a four-offset stream.

**Maintainer:** [Sheraz Zafar](https://www.sherazdevsolutions.com/) · Senior Full-Stack & Systems Engineer. These are open-source references, not client code or claims of commercial deployment.
