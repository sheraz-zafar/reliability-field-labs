// Package batch models a process-local, bounded worker pool.
package batch

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

type State string

const (
	NotStarted State = "not_started"
	Succeeded  State = "succeeded"
	Failed     State = "failed"
	Canceled   State = "canceled"
)

type Result[T any] struct {
	State State
	Value T
	Err   error
}

// Run preserves input ordering and returns one outcome per input. Cancellation
// stops admission, not goroutines: an admitted callback must return before Run
// returns. A callback returning a success after cancellation remains a success.
// A callback returning a context cancellation error is an ambiguous effect, not
// a guarantee that remote work did not commit. Callbacks must not panic.
func Run[I, O any](ctx context.Context, parallelism int, inputs []I, work func(context.Context, I) (O, error)) ([]Result[O], error) {
	if parallelism < 1 {
		return nil, fmt.Errorf("parallelism must be positive")
	}
	if work == nil {
		return nil, fmt.Errorf("work callback must be non-nil")
	}
	results := make([]Result[O], len(inputs))
	for i := range results {
		results[i].State = NotStarted
	}
	var mu sync.Mutex
	next := 0
	var wg sync.WaitGroup
	workers := parallelism
	if workers > len(inputs) {
		workers = len(inputs)
	}
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				mu.Lock()
				if next == len(inputs) || ctx.Err() != nil {
					mu.Unlock()
					return
				}
				i := next
				next++
				mu.Unlock()
				// Admission linearizes at claiming the index, so cancellation between
				// admission and callback entry still belongs to the admitted category.
				value, err := work(ctx, inputs[i])
				result := Result[O]{State: Succeeded, Value: value, Err: err}
				if err != nil {
					if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
						result.State = Canceled
					} else {
						result.State = Failed
					}
				}
				results[i] = result
			}
		}()
	}
	wg.Wait()
	for i := next; i < len(results); i++ {
		results[i].Err = ctx.Err()
	}
	return results, nil
}
