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
