package gui

import (
	"sync"
	"testing"
)

func TestEmotionRollMatchesPreviousRules(t *testing.T) {
	e := emotionState{factor: 5}
	if e.roll(6) {
		t.Fatal("r above factor should miss")
	}
	if !e.roll(5) {
		t.Fatal("r equal to factor should hit")
	}
	// A hit spends 10 and floors at 1.
	if got := e.add(0); got != 1 {
		t.Fatalf("factor after hit = %d, want 1", got)
	}
	e.add(20)
	e.roll(0)
	if got := e.add(0); got != 11 {
		t.Fatalf("factor = %d, want 11", got)
	}
}

func TestEmotionConcurrentAccess(t *testing.T) {
	e := emotionState{factor: 1}
	var wg sync.WaitGroup
	for range 100 {
		wg.Add(2)
		go func() { defer wg.Done(); e.add(1) }()
		go func() { defer wg.Done(); e.roll(1000) }()
	}
	wg.Wait()
	if got := e.add(0); got != 101 {
		t.Fatalf("factor = %d, want 101", got)
	}
}
