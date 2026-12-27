# Go: Canceled batch does not mean every item failed

Synthetic dependency-free lab: bounded workers return a stable outcome for every input even when the caller cancels. In the cancellation test, five inputs enter a pool limited to two workers. Both admitted callbacks remain held until released; the first finishes successfully (42), the second returns a wrapped context cancellation error, and three inputs are never admitted. Actual callback outcomes are not overwritten by the caller's cancellation.

| Item | Result |
|---|---|
| 0 | succeeded (42) |
| 1 | canceled (callback reported context cancellation; remote effect unknown) |
| 2–4 | not_started (no callback admitted) |

The pool claims each index under a lock and checks cancellation before admission. The claim linearizes admission; a race between admission and callback entry may therefore start an already-admitted callback with a canceled context. Cancellation cannot forcibly stop Go goroutines, and Run waits for admitted work to return. Callbacks must respect context and must not panic. A cancellation error is **not** a guarantee that a remote side effect didn't commit: reconcile with stable operation IDs before retrying writes. Ordinary errors are kept as failed; successful callbacks stay succeeded. Inputs remain in original order.

No production workload, distributed coordination, durability, forced termination, or exactly-once claim.

Tested with Go 1.27.5, 5 deterministic test cases, race suite repeated 25 times (125 test executions), vet clean.

```sh
go test -race -count=25 ./...
go vet ./...
```
