# Roadmap

## v0.1.0-alpha — in-memory core

- Explicit task dependency graph and trusted input patches.
- Generation-bound execution leases and per-task invalidation.
- Artifact provenance and reproducible synthetic demo.
- Race, differential, and regression tests.

## Proposed v0.2 — durability and integration

- Transactional storage (SQLite first), revision history and recovery.
- Lease expiry, heartbeat, bounded retries and cancellation notifications.
- A minimal HTTP worker adapter with scoped authentication.
- Benchmark real agent workflows against full restart: accepted results,
  task invocations, wall time, token usage, failure and cancellation behavior.

## Proposed v0.3 — evolving workflows

- Graph changes and task-definition version updates.
- Explicit dependency discovery experiments with conservative fallback.
- MCP/A2A adapters; separate opt-in external effect handling.
- Distributed worker execution only after stable transactional semantics.

These are proposed milestones, not implemented features.
