package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/saeedzarbi/agentdelta/engine"
)

type result struct {
	Revision            engine.Revision `json:"revision"`
	StaleResultRejected bool            `json:"stale_result_rejected"`
	InitialCompletions  int             `json:"initial_completions"`
	Recomputed          int             `json:"recomputed"`
	FullRestartTasks    int             `json:"full_restart_tasks"`
	SavedRecomputations int             `json:"saved_recomputations"`
	Final               engine.Snapshot `json:"final"`
}

func demo() (result, error) {
	p := engine.Plan{Requirements: map[string]string{"source": "2026-Q4", "audience": "engineering", "format": "pdf"},
		Tasks: []engine.Task{
			{ID: "collect", Inputs: []string{"source"}, Version: "1"},
			{ID: "analyze", DependsOn: []string{"collect"}, Version: "1"},
			{ID: "chart", DependsOn: []string{"analyze"}, Version: "1"},
			{ID: "narrative", Inputs: []string{"audience"}, DependsOn: []string{"analyze"}, Version: "1"},
			{ID: "report", Inputs: []string{"format"}, DependsOn: []string{"chart", "narrative"}, Version: "1"},
		}}
	e, err := engine.New(p)
	if err != nil {
		return result{}, err
	}
	out := result{FullRestartTasks: len(p.Tasks)}
	// Simulated workers; hold narrative while the user's audience changes.
	var stale engine.Lease
	for {
		l, err := e.ClaimReady()
		if errors.Is(err, engine.ErrNotReady) {
			break
		}
		if err != nil {
			return out, err
		}
		if l.TaskID == "narrative" {
			stale = l
			break
		}
		if _, err = e.Complete(l, "fixture:"+l.TaskID); err != nil {
			return out, err
		}
		out.InitialCompletions++
	}
	out.Revision, err = e.Revise(1, map[string]string{"audience": "executives"})
	if err != nil {
		return out, err
	}
	_, err = e.Complete(stale, "late engineering narrative")
	out.StaleResultRejected = errors.Is(err, engine.ErrStale)
	if !out.StaleResultRejected {
		return out, fmt.Errorf("old result was not rejected")
	}
	for {
		l, err := e.ClaimReady()
		if errors.Is(err, engine.ErrNotReady) {
			break
		}
		if err != nil {
			return out, err
		}
		if _, err = e.Complete(l, "fixture:"+l.TaskID+":"+l.Requirements["audience"]); err != nil {
			return out, err
		}
		out.Recomputed++
	}
	out.Final = e.Snapshot()
	for _, task := range out.Final.Tasks {
		if task.Status != engine.Done {
			return out, fmt.Errorf("task %s incomplete", task.ID)
		}
	}
	out.SavedRecomputations = out.FullRestartTasks - out.Recomputed
	return out, nil
}

func main() {
	if len(os.Args) != 2 || os.Args[1] != "demo" {
		fmt.Fprintln(os.Stderr, "usage: agentdelta demo")
		os.Exit(2)
	}
	r, err := demo()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	if err = encoder.Encode(r); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
