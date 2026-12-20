package main

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestSharedBudget(t *testing.T) {
	r := runner{retries: 1}
	calls := 0
	if err := r.call(context.Background(), time.Second, func(context.Context) error {
		calls++
		if calls == 1 {
			return transient
		}
		return nil
	}); err != nil || calls != 2 {
		t.Fatalf("calls=%d error=%v", calls, err)
	}
	if err := r.call(context.Background(), time.Second, func(context.Context) error { return transient }); !errors.Is(err, exhausted) {
		t.Fatal(err)
	}
}
func TestPermanentErrorDoesNotRetry(t *testing.T) {
	r := runner{retries: 2}
	want := errors.New("invalid input")
	calls := 0
	err := r.call(context.Background(), time.Second, func(context.Context) error { calls++; return want })
	if err != want || calls != 1 || r.retries != 2 {
		t.Fatalf("calls=%d retries=%d error=%v", calls, r.retries, err)
	}
}
func TestCanceledParentDoesNotInvokeTool(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := runner{retries: 1}
	if err := r.call(ctx, time.Second, func(context.Context) error { t.Fatal("tool invoked after cancellation"); return nil }); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
func TestToolSeesParentDeadline(t *testing.T) {
	parent, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	deadline, _ := parent.Deadline()
	r := runner{}
	err := r.call(parent, time.Hour, func(ctx context.Context) error {
		got, ok := ctx.Deadline()
		if !ok || !got.Equal(deadline) {
			t.Fatalf("deadline=%v want %v", got, deadline)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
