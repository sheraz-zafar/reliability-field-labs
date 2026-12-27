package batch

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
)

func TestCancellationPreservesAdmissionAndWaits(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	entered := make(chan int, 2)
	release := make(chan struct{})
	done := make(chan []Result[int], 1)
	go func() {
		r, _ := Run(ctx, 2, []int{0, 1, 2, 3, 4}, func(c context.Context, n int) (int, error) {
			entered <- n
			<-release
			if n == 0 {
				return 42, nil
			}
			return 0, fmt.Errorf("remote outcome unknown: %w", c.Err())
		})
		done <- r
	}()
	a, b := <-entered, <-entered
	if a+b != 1 || a == b {
		t.Fatalf("unexpected admission %d %d", a, b)
	}
	cancel()
	select {
	case <-done:
		t.Fatal("returned while callbacks held")
	default:
	}
	close(release)
	got := <-done
	if got[0].State != Succeeded || got[0].Value != 42 || got[1].State != Canceled || !errors.Is(got[1].Err, context.Canceled) {
		t.Fatalf("outcomes %+v", got)
	}
	for i := 2; i < len(got); i++ {
		if got[i].State != NotStarted || !errors.Is(got[i].Err, context.Canceled) {
			t.Fatalf("item %d: %+v", i, got[i])
		}
	}
}

func TestPreCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	got, err := Run(ctx, 2, []int{1, 2}, func(context.Context, int) (int, error) { t.Error("unexpected callback"); return 0, nil })
	if err != nil || len(got) != 2 || got[0].State != NotStarted || got[1].State != NotStarted {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestBoundedPoolAndStableResults(t *testing.T) {
	var live, peak atomic.Int32
	started := make(chan struct{}, 3)
	gate := make(chan struct{})
	done := make(chan []Result[int], 1)
	go func() {
		r, _ := Run(context.Background(), 3, []int{0, 1, 2, 3, 4, 5, 6}, func(_ context.Context, i int) (int, error) {
			n := live.Add(1)
			defer live.Add(-1)
			for old := peak.Load(); n > old; old = peak.Load() {
				if peak.CompareAndSwap(old, n) {
					break
				}
			}
			if i < 3 {
				started <- struct{}{}
				<-gate
			}
			if i == 4 {
				return 0, errors.New("upstream")
			}
			return i * 2, nil
		})
		done <- r
	}()
	for i := 0; i < 3; i++ {
		<-started
	}
	if peak.Load() != 3 {
		t.Fatalf("peak %d", peak.Load())
	}
	close(gate)
	r := <-done
	if peak.Load() != 3 {
		t.Fatalf("peak %d", peak.Load())
	}
	for i, v := range r {
		if i == 4 {
			if v.State != Failed || v.Err == nil {
				t.Fatalf("%+v", v)
			}
		} else if v.State != Succeeded || v.Value != i*2 {
			t.Fatalf("item %d %+v", i, v)
		}
	}
}

func TestInvalidAndEmpty(t *testing.T) {
	f := func(context.Context, int) (int, error) { return 0, nil }
	if _, err := Run(context.Background(), 0, []int{1}, f); err == nil {
		t.Fatal("invalid accepted")
	}
	if _, err := Run[int, int](context.Background(), 1, []int{1}, nil); err == nil {
		t.Fatal("nil accepted")
	}
	if r, err := Run(context.Background(), 100, []int{}, f); err != nil || len(r) != 0 {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestDeadlineErrorClassification(t *testing.T) {
	r, err := Run(context.Background(), 1, []int{0, 1}, func(_ context.Context, i int) (int, error) {
		if i == 0 {
			return 0, fmt.Errorf("timeout: %w", context.DeadlineExceeded)
		}
		return 9, nil
	})
	if err != nil || r[0].State != Canceled || r[1].State != Succeeded {
		t.Fatalf("%+v %v", r, err)
	}
}
