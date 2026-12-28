# Design and threat model

## Execution contract

A workflow is a fixed acyclic graph. Each task declares requirement keys,
parent tasks and an implementation version. A worker is expected to consume
only these inputs and provide an output. Changing an input outside this
contract (e.g. live data changing behind the same identifier) is not tracked;
use content-addressed input versions or explicit requirement revisions.

Each workflow starts at global revision 1. Each task has a generation counter
and state (pending, running, done or failed). A claim assigns a unique run
number within that workflow and snapshots its effective inputs and parents.
Complete and Fail require a matching workflow ID, task ID, generation,
run number and starting revision. The global revision need not still match.

Revision uses compare-and-swap on the global revision. Unknown keys reject
the whole patch. Equal-value patches do not increment the revision. For each
changed input, traverse the topologically sorted tasks: invalidate a task if
it consumes a changed key or any parent is invalidated. An invalidation
increments its generation, drops its current artifact and active attempt,
and sets it pending. The revision report's interrupted list means *leases
invalidated*, not worker processes forcibly stopped.

All state transitions are serialized under a mutex. Whether Complete or
Revise happens first, after Revise returns there is no accepted obsolete
artifact for an affected task. Unaffected tasks can continue concurrently.
A process restart loses all state. Run IDs and generations are in-memory
counters, not distributed fencing tokens.

Artifact digests are computed using SHA-256 over JSON-encoded task identity,
version, effective requirements, parent digests and output; provenance
metadata (generation and revision) does not enter the digest. The digest
is reproducible for identical values, not evidence that an output is correct.

The engine/revision path is O(V + E + I) in graph size for V tasks, E edges,
and I input references (excluding patch sorting, digest hashing and allocation).
Scheduling currently scans the fixed order; this is intentionally simple.

## Related approaches and differentiation

Incremental build systems, workflow engines, versioned agent state, and
optimistic concurrency control are established ideas. Versioned agent
workspaces such as AgentSQL also address stale publication. AgentDelta does
not claim these concepts are novel. It explores a narrow practical contract:
explicit user requirement changes, task-level selective invalidation and
late-result rejection in a Go agent execution library.

A2A and MCP adapters are possible integrations, not implemented protocol
features. Stopping an external task is distinct from refusing to accept its
result. A worker can still perform operations after its lease becomes stale.
Any external effect requires a separately designed trusted transactional gate
or compensating action protocol.

## Validation

- Unit tests cover invalid graphs, atomic patches, no-op revisions, stale
  completions/failures, retry, replay, cross-workflow isolation and copies.
- Concurrent completion/revision stress tests verify no old artifact survives.
- Fixed-seed generated DAGs compare invalidation against independent
  reachability and final artifact digests against full recomputation.
- The CLI demonstrates a concrete mid-run requirement change.

The rebuild-equivalence property is tested with deterministic workers. It
does not imply equivalent natural-language output for nondeterministic LLMs.
