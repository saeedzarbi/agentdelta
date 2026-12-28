# AgentDelta

**Change the goal, not the entire execution.**

AgentDelta is an experimental Go library for revision-aware agent workflows.
When a user changes a declared requirement mid-execution, it invalidates only
the affected tasks and their descendants, reuses unaffected artifacts, and
rejects results from superseded execution attempts.

This is an alpha execution ledger, not an LLM framework or a production agent sandbox.

## The problem

An agent workflow can involve expensive research, transformations, and report
generation. A requirement can change while some tasks are running. Restarting
everything wastes work; accepting late outputs from the old requirement risks
mixing incompatible results.

AgentDelta combines an explicit dependency graph with per-task generation
numbers and single-attempt leases. An unrelated task can finish after a global
revision, whereas an affected task cannot commit an obsolete result.

## Quick start

Requires Go 1.23 or newer. No third-party Go dependencies.

```sh
go run ./cmd/agentdelta demo
go test -race ./...
go vet ./...
```

The reproducible demo has five tasks:

```mermaid
flowchart LR
  S[Source] --> C[Collect]
  C --> A[Analyze]
  A --> H[Chart]
  A --> N[Narrative]
  U[Audience] --> N
  H --> R[Report]
  N --> R
  F[Format] --> R
```

A user changes the audience from engineering to executives while Narrative
is running. Collect, Analyze, and Chart remain valid. Narrative and Report need
execution under the new requirement. The obsolete Narrative result is rejected.

| Metric | Full restart | AgentDelta |
|---|---:|---:|
| Tasks executed after revision | 5 | 2 |
| Previously completed tasks reused | 0 | 3 |

This is a deterministic simulated workload, not an LLM cost or latency benchmark.

## Integrate a worker

```go
e, err := engine.New(engine.Plan{
    Requirements: map[string]string{"audience": "engineering"},
    Tasks: []engine.Task{
        {ID: "research", Version: "1"},
        {ID: "report", Version: "1", Inputs: []string{"audience"},
            DependsOn: []string{"research"}},
    },
})
if err != nil {
    return err
}
lease, err := e.ClaimReady()
if err != nil {
    return err
}
// Your worker uses lease.Requirements and lease.Dependencies.
_, err = e.Complete(lease, "research artifact")
if err != nil {
    return err
}
_, err = e.Revise(e.Snapshot().Revision, map[string]string{
    "audience": "executives",
})
return err
```

Import `github.com/saeedzarbi/agentdelta/engine` after publishing the
module. See the demo for a complete executable example.

### API

| Method | Contract |
|---|---|
| New | Validate and copy a DAG with declared requirements |
| ClaimReady | Issue one execution lease for the next runnable task |
| Complete | Atomically accept a current result, or return ErrStale |
| Fail / Retry | Record failed attempts and enable an explicit retry |
| Revise | Apply an explicit requirement patch using expected revision |
| Snapshot | Inspect copied task states and artifacts |

## What it guarantees (within this process)

- Atomic requirement revision and result acceptance.
- Transitive invalidation for declared dependencies.
- Late, replayed, failed-attempt and other-workflow leases cannot commit results.
- Unaffected tasks retain completed artifacts or active leases.
- Artifact digests include task version, declared input values, parent digests,
  and output.

## What it does not guarantee

- No persistent state, distributed coordination, lease timeout, worker recovery,
  or cancellation delivery.
- No semantic dependency discovery from natural language. The caller must declare
  every relevant dependency and translate user messages to trusted patches.
- No protection from untrusted workers or false outputs. Lease maps are snapshots,
  not a secure sandbox. External side effects are not fenced or undone.
- No live LLM integration or measured real-world token/cost savings yet.
- Fixed graph; requirements can change but task topology and implementation
  versions cannot change within a workflow.

See [design notes](docs/design.md) and [roadmap](docs/roadmap.md).
