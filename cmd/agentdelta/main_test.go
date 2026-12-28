package main

import "testing"

func TestDemo(t *testing.T) {
	r, err := demo()
	if err != nil {
		t.Fatal(err)
	}
	if !r.StaleResultRejected || r.InitialCompletions != 3 || r.Recomputed != 2 || r.FullRestartTasks != 5 || r.SavedRecomputations != 3 {
		t.Fatalf("unexpected demo: %+v", r)
	}
}
