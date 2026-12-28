<p align="center">
  <img src="docs/assets/banner.svg" alt="AgentDelta — change the goal, not the entire execution" width="100%">
</p>

<p align="center">
  <a href="https://github.com/saeedzarbi/agentdelta/actions/workflows/ci.yml"><img src="https://github.com/saeedzarbi/agentdelta/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="go.mod"><img src="https://img.shields.io/badge/Go-1.23%2B-00ADD8?logo=go&amp;logoColor=white" alt="Go 1.23 or newer"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-60D6BD" alt="MIT license"></a>
  <a href="CHANGELOG.md"><img src="https://img.shields.io/badge/Status-Alpha-F9BA68" alt="Alpha"></a>
</p>

<p align="center">
  <a href="#quickstart">Quickstart</a> ·
  <a href="#how-it-works">How it works</a> ·
  <a href="#validation">Validation</a> ·
  <a href="docs/design.md">Design</a> ·
  <a href="docs/roadmap.md">Roadmap</a>
</p>

# AgentDelta

**Revision-aware execution for agentic AI.** A lightweight Go library that
selectively invalidates stale tasks when requirements change mid-workflow,
preserves valid work, and rejects late results from superseded attempts.

## Why AgentDelta?

An agent is halfway through a workflow when its user changes the requirements.
A full restart wastes completed work. Continuing without revision awareness
risks combining incompatible artifacts.

AgentDelta treats a requirement change as a first-class execution event.
It combines declared dependency graphs, task generations and execution leases
so independent work can continue while affected tasks are recomputed.

This is an experimental execution ledger, not an LLM framework, a semantic
planner, or a production security sandbox.

## Quickstart

Go 1.23+ is required. The core has no third-party Go dependencies.

```bash
git clone https://github.com/saeedzarbi/agentdelta.git
cd agentdelta
go run ./cmd/agentdelta demo
```

The example changes the report audience while the narrative worker is running:

```json
{
  "changed": ["audience"],
  "invalidated": ["narrative", "report"],
  "preserved": ["collect", "analyze", "chart"],
  "stale_result_rejected": true,
  "recomputed": 2,
  "full_restart_tasks": 5
}
```

*Selected fields from the actual demo output.*

## How it works

```mermaid
flowchart LR
  S[Source] --> C[Collect]
  C --> A[Analyze]
  A --> H[Chart]
  A --> N[Narrative]
  U[Audience revised] --> N
  H --> R[Report]
  N --> R
  F[Format] --> R
  classDef keep fill:#daf5e9,stroke:#278a74,color:#164138
  classDef redo fill:#fff0d6,stroke:#ce8b32,color:#543b18
  class C,A,H keep
  class U,N,R redo
```

1. **Declare:** tasks identify the requirement keys and upstream artifacts they consume.
2. **Claim:** a runnable task receives a generation-bound execution lease.
3. **Revise:** a trusted patch invalidates dependent tasks and their descendants.
4. **Commit:** only current execution attempts can publish artifacts.

An unrelated task may finish across a global revision. An affected task's old
lease cannot commit a result.

| After an audience revision | Full restart | AgentDelta |
|---|---:|---:|
| Tasks executed | 5 | 2 |
| Completed artifacts reused | 0 | 3 |
| Late stale result | No policy assumed | Rejected by engine |

The example demonstrates 60% fewer task executions **after this simulated
revision**; it is not evidence of real-world LLM token, cost, or latency savings.

## Integrate a worker

See [the runnable report example](examples/report/main.go).

```go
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
            {ID: "report", Version: "1", Inputs: []string{"audience"},
                DependsOn: []string{"research"}},
        },
    })
    if err != nil { log.Fatal(err) }

    lease, err := e.ClaimReady()
    if err != nil { log.Fatal(err) }
    if _, err := e.Complete(lease, "research artifact"); err != nil {
        log.Fatal(err)
    }
    revision, err := e.Revise(1, map[string]string{"audience": "executives"})
    if err != nil { log.Fatal(err) }
    fmt.Println(revision.Invalidated) // [report]
}
```

| API | Contract |
|---|---|
| `New` | Validate and copy a DAG with declared requirements |
| `ClaimReady` | Claim the next runnable task with an execution lease |
| `Complete` | Atomically accept a current result or reject it as stale |
| `Fail` / `Retry` | Record failure and enable explicit retries |
| `Revise` | Atomically apply a patch using an expected revision |
| `Snapshot` | Inspect immutable copies of the current state |

## Validation

```bash
go test -race -cover ./...
go vet ./...
go test -run '^$' -bench BenchmarkRevise1000 ./engine
```

The tests cover invalid graphs, atomic patches, stale and replayed leases,
unaffected work, concurrent completion/revision and differential validation
against full rebuild across 100 fixed-seed generated DAGs. BenchmarkRevise1000
measures the in-memory revision path on a synthetic 1,000-task graph; it does
not benchmark LLMs or worker execution. See [validation](docs/validation.md)
for reproducibility details.

## Scope and limitations

- Correct invalidation requires complete, explicit dependency declarations.
- State is in-memory and process-local; there is no persistence or recovery.
- Task topology and implementation versions are fixed within a workflow.
- Lease invalidation rejects results, but does not stop or undo external effects.
- No live LLM integration, untrusted-worker isolation or semantic inference yet.

AgentDelta builds on established incremental computation and optimistic
concurrency ideas. It does not claim that those ideas are novel.
Read the [design notes](docs/design.md) for precise guarantees and trade-offs.

## Project

- [Design and threat model](docs/design.md)
- [Validation and benchmark](docs/validation.md)
- [Roadmap](docs/roadmap.md)
- [Contributing](CONTRIBUTING.md)
- [Security policy](SECURITY.md)
- [Changelog](CHANGELOG.md)

MIT licensed. Feedback, reproducible bug reports, and integration use cases
are welcome.
