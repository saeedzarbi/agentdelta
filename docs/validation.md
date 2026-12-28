# Validation

The initial alpha was tested locally using Go 1.25.5 on Linux/amd64.
The GitHub Actions matrix targets Go 1.23 and 1.25.

```sh
go test -race -cover ./...
go vet ./...
go build ./...
go run ./cmd/agentdelta demo
go run ./examples/report
go test -run '^$' -bench BenchmarkRevise1000 -benchtime=300ms ./engine
```

The test suite includes 100 generated DAGs (seed 42, 30 nodes each).
Each compares selective invalidation against independent graph reachability
and the final digests against a full rebuild using deterministic workers.
A second stress test races revision with completion 100 times.

Initial measurements:

| Test | Result |
|---|---|
| Unit and subtest cases | 17 passed |
| Engine statement coverage | 97.0% |
| Race detector | Passed |
| Vet and build | Passed |
| Simulated five-task report revision | 2 tasks executed instead of 5; stale result rejected |

A synthetic in-memory benchmark on a 1,000-task graph with 100 tasks
directly consuming the changed input measured approximately 74.5 µs per
revision locally (AMD EPYC 9V74, Go 1.25.5, 5,151 iterations). This measures
revision bookkeeping only and is hardware/workload-dependent; it is not
a claim about LLM execution performance. See the benchmark source in
[engine/engine_test.go](../engine/engine_test.go).
