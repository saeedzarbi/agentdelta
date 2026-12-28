# Contributing to AgentDelta

AgentDelta is an alpha Go execution ledger. The most useful contributions
are reproducible reports of incorrectly invalidated or accepted artifacts,
real-world workflow examples, and tests for execution races.

## Local development

Go 1.23 or newer is required.

```sh
gofmt -w engine cmd examples
go vet ./...
go test -race -cover ./...
go run ./cmd/agentdelta demo
```

Open an issue for significant design changes before implementing them.
Keep pull requests focused and include regression tests and updated
documentation for changes in execution semantics. Explain the assumptions
behind benchmarks; do not present simulated savings as LLM cost savings.

Do not submit secrets, private agent traces, or sensitive tool outputs.
For vulnerabilities, follow [SECURITY.md](SECURITY.md).
