package main

import (
	"fmt"
	"log"

	"github.com/saeedzarbi/agentdelta/engine"
)

func main() {
	e, err := engine.New(engine.Plan{
		Requirements: map[string]string{"audience": "engineering"},
		Tasks: []engine.Task{
			{ID: "research", Version: "1"},
			{ID: "report", Version: "1", Inputs: []string{"audience"}, DependsOn: []string{"research"}},
		},
	})
	if err != nil {
		log.Fatal(err)
	}
	lease, err := e.ClaimReady()
	if err != nil {
		log.Fatal(err)
	}
	if _, err := e.Complete(lease, "research artifact"); err != nil {
		log.Fatal(err)
	}
	revision, err := e.Revise(1, map[string]string{"audience": "executives"})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(revision.Invalidated)
}
