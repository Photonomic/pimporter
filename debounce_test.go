package main

import (
	"sync"
	"testing"
	"time"
)

func TestDebouncer_CollapsesRapidTriggers(t *testing.T) {
	var mu sync.Mutex
	calls := map[string]int{}
	d := newDebouncer(40*time.Millisecond, func(p string) {
		mu.Lock()
		calls[p]++
		mu.Unlock()
	})

	for i := 0; i < 5; i++ {
		d.trigger("a.jpg")
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(120 * time.Millisecond)

	mu.Lock()
	defer mu.Unlock()
	if calls["a.jpg"] != 1 {
		t.Errorf("expected 1 collapsed call, got %d", calls["a.jpg"])
	}
}

func TestClaim_PreventsDuplicateProcessing(t *testing.T) {
	if !claim("/x/a.jpg") {
		t.Fatal("first claim should succeed")
	}
	if claim("/x/a.jpg") {
		t.Fatal("second claim of an in-flight path must fail (prevents double-bordering)")
	}
	if !claim("/x/b.jpg") {
		t.Fatal("a different path should claim independently")
	}
	release("/x/a.jpg")
	if !claim("/x/a.jpg") {
		t.Fatal("claim should succeed again after release")
	}
	release("/x/a.jpg")
	release("/x/b.jpg")
}
