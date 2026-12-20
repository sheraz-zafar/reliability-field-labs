// A deterministic lab for bounded agent tool calls. All tools are simulated.
package main

import (
	"context"
	"errors"
	"fmt"
	"time"
)

var transient = errors.New("temporary provider failure")
var exhausted = errors.New("workflow retry budget exhausted")

// runner is owned by one sequential workflow. One attempt per tool is free;
// extra attempts draw from a budget shared across all steps.
type runner struct{ retries int }

func (r *runner) call(ctx context.Context, max time.Duration, tool func(context.Context) error) error {
	ctx, cancel := context.WithTimeout(ctx, max)
	defer cancel()
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := tool(ctx)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !errors.Is(err, transient) {
			return err
		}
		if r.retries == 0 {
			return exhausted
		}
		r.retries--
	}
}
func demo(ctx context.Context) {
	r := runner{retries: 2}
	for _, step := range []struct {
		name    string
		outages int
	}{{"lookup", 1}, {"rank", 2}, {"verify", 0}} {
		attempts := 0
		err := r.call(ctx, 100*time.Millisecond, func(context.Context) error {
			attempts++
			if attempts <= step.outages {
				return transient
			}
			return nil
		})
		fmt.Printf("%s: attempts=%d remaining_retries=%d outcome=%v\n", step.name, attempts, r.retries, err)
		if err != nil {
			break
		}
	}
}
func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
	defer cancel()
	demo(ctx)
}
