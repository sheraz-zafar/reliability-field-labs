# Reliability Field Labs

Five runnable references for the failures that happen after a system ships, from backend admission to mobile state. All examples use synthetic workloads. [Jump to the mobile labs](#mobile-labs).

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

## Mobile labs

Download and extract the [mobile source and test bundle](mobile-reliability-labs.zip) for the native project layouts, manifests and test commands. The examples do not require a server; tests run without a physical device.

### 03 · Kotlin: A save finishes after you type again

[Draft sync state machine and six scenarios](DraftSync.kt). An acknowledgement marks only the snapshot that was sent as saved. New edits stay pending, a retry repeats the original request key and payload, and a real revision conflict stops writes until the user chooses a version. This JVM reference keeps state in memory; process-death recovery needs persistence and server-side idempotency.

### 04 · React Native: Cancel the old request, but distrust late replies

[Search screen](SearchScreen.tsx) and [component tests](SearchScreen.test.tsx). Cancelling the transport helps, but it cannot guarantee that an older result never arrives. The screen pairs abort with a request generation check. Tests cover stale results, clearing while pending, error recovery, and unmount. The screen uses a synthetic transport; bundle includes a pinned test project, not a device binary.

### 05 · Flutter: A failed write shouldn't undo newer taps

[Optimistic quantity widget](QuantityRepair.dart) and [widget tests](QuantityRepair.test.dart). The UI applies intent immediately, sends one absolute-value write at a time, skips superseded values, and rolls back only the latest definitively rejected write. This does not model ambiguous network timeouts or offline persistence.

**Maintainer:** [Sheraz Zafar](https://www.sherazdevsolutions.com/) · Senior Full-Stack & Systems Engineer. These are open-source references, not client code or claims of commercial deployment.
