// Package gate demonstrates a bounded, non-queueing admission gate for a slow dependency.
package gate

import (
	"context"
	"errors"
	"fmt"
	"time"
)

var ErrSaturated = errors.New("dependency admission limit reached")

// Gate limits concurrent calls. Construct it with New and share it across requests.
type Gate struct {
	slots  chan struct{}
	budget time.Duration
}

func New(limit int, budget time.Duration) (*Gate, error) {
	if limit < 1 || budget <= 0 {
		return nil, fmt.Errorf("positive concurrency limit and time budget required")
	}
	return &Gate{slots: make(chan struct{}, limit), budget: budget}, nil
}

// Run admits a callback immediately or rejects it without queueing. The callback
// must honor its context: a deadline signals cancellation, not forced termination.
// A slot is released only after the callback returns, even after a deadline.
func (g *Gate) Run(parent context.Context, work func(context.Context) error) error {
	if err := parent.Err(); err != nil {
		return err
	}
	select {
	case g.slots <- struct{}{}:
		defer func() { <-g.slots }()
	default:
		return ErrSaturated
	}
	ctx, cancel := context.WithTimeout(parent, g.budget)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return err
	}
	err := work(ctx)
	if stop := ctx.Err(); stop != nil {
		return stop
	}
	return err
}
