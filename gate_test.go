package gate_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	gate "github.com/sheraz-zafar/reliability-field-labs"
)

func TestRejectsOverloadAndRecovers(t *testing.T) {
	g, _ := gate.New(1, time.Second)
	entered, release, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		done <- g.Run(context.Background(), func(ctx context.Context) error {
			close(entered)
			select {
			case <-release:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		})
	}()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("worker never entered")
	}
	called := false
	err := g.Run(context.Background(), func(context.Context) error { called = true; return nil })
	close(release)
	if !errors.Is(err, gate.ErrSaturated) || called {
		t.Fatalf("overload: called=%v, err=%v", called, err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if err := g.Run(context.Background(), func(context.Context) error { return nil }); err != nil {
		t.Fatal(err)
	}
}

func TestChildDeadlineAndSlotHeldUntilWorkExits(t *testing.T) {
	g, _ := gate.New(1, 15*time.Millisecond)
	expired, release, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		done <- g.Run(context.Background(), func(ctx context.Context) error {
			<-ctx.Done()
			close(expired)
			<-release
			return nil
		})
	}()
	select {
	case <-expired:
	case <-time.After(time.Second):
		close(release)
		t.Fatal("deadline did not reach worker")
	}
	blocked := g.Run(context.Background(), func(context.Context) error { return nil })
	close(release)
	if !errors.Is(blocked, gate.ErrSaturated) {
		t.Fatalf("expired work still owns its slot, got %v", blocked)
	}
	if err := <-done; !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("deadline was swallowed: %v", err)
	}
}

func TestParentDeadlineWinsAndCancellationIsPropagated(t *testing.T) {
	g, _ := gate.New(1, time.Minute)
	parent, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	want, _ := parent.Deadline()
	var got time.Time
	err := g.Run(parent, func(ctx context.Context) error {
		got, _ = ctx.Deadline()
		cancel()
		<-ctx.Done()
		return nil
	})
	if !got.Equal(want) || !errors.Is(err, context.Canceled) {
		t.Fatalf("deadline=%v want=%v error=%v", got, want, err)
	}
	if err := g.Run(parent, func(context.Context) error { t.Fatal("ran canceled work"); return nil }); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestCallbackErrorIsPreservedAndDoesNotLeakSlot(t *testing.T) {
	g, _ := gate.New(1, time.Second)
	want := errors.New("upstream failed")
	if err := g.Run(context.Background(), func(context.Context) error { return want }); !errors.Is(err, want) {
		t.Fatalf("expected callback error, got %v", err)
	}
	if err := g.Run(context.Background(), func(context.Context) error { return nil }); err != nil {
		t.Fatal(err)
	}
}

func TestRejectsInvalidConfig(t *testing.T) {
	for _, tc := range []struct {
		limit  int
		budget time.Duration
	}{{0, time.Second}, {1, 0}, {-1, time.Second}, {1, -time.Second}} {
		if _, err := gate.New(tc.limit, tc.budget); err == nil {
			t.Fatalf("accepted invalid config: %+v", tc)
		}
	}
}

// ExampleGate_Run shows the happy path without timing or external services.
func ExampleGate_Run() {
	g, _ := gate.New(4, time.Second)
	err := g.Run(context.Background(), func(ctx context.Context) error {
		if _, bounded := ctx.Deadline(); bounded {
			fmt.Println("dependency deadline set")
		}
		return nil
	})
	fmt.Println(err)
	// Output:
	// dependency deadline set
	// <nil>
}
