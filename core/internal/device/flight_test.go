package device

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestFlightGroupRunsDifferentKeysConcurrently(t *testing.T) {
	var g flightGroup[int]
	release := make(chan struct{})
	started := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, _ = g.do(context.Background(), "slow", func() int {
			close(started)
			<-release
			return 1
		})
	}()
	<-started

	done := make(chan int, 1)
	go func() {
		v, _ := g.do(context.Background(), "other", func() int { return 2 })
		done <- v
	}()
	select {
	case v := <-done:
		if v != 2 {
			t.Fatalf("other key returned %d", v)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a call for another key waited for the slow one")
	}
	close(release)
	wg.Wait()
}

func TestFlightGroupSharesOneCallAndReleasesACanceledWaiter(t *testing.T) {
	var g flightGroup[int]
	release := make(chan struct{})
	started := make(chan struct{})
	var runs int
	var mu sync.Mutex
	leader := make(chan int, 1)
	go func() {
		v, _ := g.do(context.Background(), "k", func() int {
			mu.Lock()
			runs++
			mu.Unlock()
			close(started)
			<-release
			return 7
		})
		leader <- v
	}()
	<-started

	ctx, cancel := context.WithCancel(context.Background())
	waiting := make(chan error, 1)
	go func() {
		_, err := g.do(ctx, "k", func() int { t.Error("a waiter ran the work"); return 0 })
		waiting <- err
	}()
	sharing := make(chan int, 1)
	go func() {
		v, _ := g.do(context.Background(), "k", func() int { t.Error("a sharing caller ran the work"); return 0 })
		sharing <- v
	}()
	time.Sleep(50 * time.Millisecond)
	cancel()
	select {
	case err := <-waiting:
		if err == nil {
			t.Fatal("a canceled waiter returned no error")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a canceled waiter did not return while the call ran")
	}

	close(release)
	if v := <-leader; v != 7 {
		t.Errorf("leader = %d", v)
	}
	if v := <-sharing; v != 7 {
		t.Errorf("sharing caller = %d, want the shared result", v)
	}
	mu.Lock()
	defer mu.Unlock()
	if runs != 1 {
		t.Errorf("the work ran %d times, want 1", runs)
	}
}

func TestFlightGroupRerunsAfterTheLeaderWasCanceled(t *testing.T) {
	var g flightGroup[string]
	leaderCtx, cancelLeader := context.WithCancel(context.Background())
	started := make(chan struct{})
	release := make(chan struct{})
	go func() {
		_, _ = g.do(leaderCtx, "k", func() string {
			close(started)
			<-release
			return "abandoned"
		})
	}()
	<-started

	got := make(chan string, 1)
	go func() {
		v, _ := g.do(context.Background(), "k", func() string { return "fresh" })
		got <- v
	}()
	time.Sleep(50 * time.Millisecond)
	cancelLeader()
	close(release)
	select {
	case v := <-got:
		if v != "fresh" {
			t.Fatalf("a waiter took the canceled leader's result %q", v)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a waiter never ran after the leader was canceled")
	}
}
