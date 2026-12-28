// Package engine provides an in-memory, revision-aware execution ledger for
// explicitly declared agent task graphs. It does not execute external actions.
package engine

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"
)

var (
	ErrConflict = errors.New("revision conflict")
	ErrStale    = errors.New("stale or invalid execution lease")
	ErrNotReady = errors.New("task not ready")
)

type Status string

const (
	Pending Status = "pending"
	Running Status = "running"
	Done    Status = "done"
	Failed  Status = "failed"
)

// Task declares all requirements, upstream artifacts and a stable implementation version.
type Task struct {
	ID        string   `json:"id"`
	Inputs    []string `json:"inputs"`
	DependsOn []string `json:"depends_on"`
	Version   string   `json:"version"`
}

type Plan struct {
	Requirements map[string]string `json:"requirements"`
	Tasks        []Task            `json:"tasks"`
}

// Artifact is immutable within the engine and copied into execution leases.
type Artifact struct {
	TaskID          string `json:"task_id"`
	Digest          string `json:"digest"`
	Output          string `json:"output"`
	Generation      uint64 `json:"generation"`
	StartedRevision uint64 `json:"started_revision"`
}

// Lease is a generation-bound execution capability. Callers must not use a
// lease as authorization to perform irreversible external effects.
type Lease struct {
	WorkflowID   string              `json:"workflow_id"`
	TaskID       string              `json:"task_id"`
	Generation   uint64              `json:"generation"`
	RunID        uint64              `json:"run_id"`
	Revision     uint64              `json:"revision"`
	Requirements map[string]string   `json:"requirements"`
	Dependencies map[string]Artifact `json:"dependencies"`
}

type TaskState struct {
	ID         string    `json:"id"`
	Status     Status    `json:"status"`
	Generation uint64    `json:"generation"`
	Artifact   *Artifact `json:"artifact,omitempty"`
}

type Revision struct {
	Before      uint64   `json:"before"`
	After       uint64   `json:"after"`
	Changed     []string `json:"changed"`
	Invalidated []string `json:"invalidated"`
	Preserved   []string `json:"preserved"`
	Interrupted []string `json:"interrupted"`
}

type Snapshot struct {
	WorkflowID   string            `json:"workflow_id"`
	Revision     uint64            `json:"revision"`
	Requirements map[string]string `json:"requirements"`
	Tasks        []TaskState       `json:"tasks"`
}

type state struct {
	status          Status
	generation      uint64
	activeRun       uint64
	startedRevision uint64
	artifact        *Artifact
}

type Engine struct {
	mu           sync.Mutex
	id           string
	revision     uint64
	nextRun      uint64
	requirements map[string]string
	tasks        map[string]Task
	states       map[string]*state
	children     map[string][]string
	order        []string
}

// New validates an acyclic, fully declared graph and copies the caller's data.
func New(plan Plan) (*Engine, error) {
	if len(plan.Tasks) == 0 {
		return nil, errors.New("plan must contain tasks")
	}
	for key := range plan.Requirements {
		if key == "" {
			return nil, errors.New("empty requirement key")
		}
	}
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return nil, fmt.Errorf("workflow ID: %w", err)
	}
	e := &Engine{
		id: hex.EncodeToString(raw[:]), revision: 1, requirements: maps.Clone(plan.Requirements),
		tasks: map[string]Task{}, states: map[string]*state{}, children: map[string][]string{},
	}
	for _, task := range plan.Tasks {
		if task.ID == "" || task.Version == "" {
			return nil, errors.New("task ID and version required")
		}
		if _, ok := e.tasks[task.ID]; ok {
			return nil, fmt.Errorf("duplicate task %q", task.ID)
		}
		task.Inputs = slices.Clone(task.Inputs)
		task.DependsOn = slices.Clone(task.DependsOn)
		slices.Sort(task.Inputs)
		slices.Sort(task.DependsOn)
		for i, key := range task.Inputs {
			if _, ok := plan.Requirements[key]; !ok {
				return nil, fmt.Errorf("task %q: unknown input %q", task.ID, key)
			}
			if i > 0 && key == task.Inputs[i-1] {
				return nil, fmt.Errorf("task %q: duplicate input %q", task.ID, key)
			}
		}
		for i, dep := range task.DependsOn {
			if i > 0 && dep == task.DependsOn[i-1] {
				return nil, fmt.Errorf("task %q: duplicate dependency %q", task.ID, dep)
			}
		}
		e.tasks[task.ID] = task
		e.states[task.ID] = &state{status: Pending, generation: 1}
	}
	indegree := make(map[string]int, len(e.tasks))
	for id, task := range e.tasks {
		indegree[id] = len(task.DependsOn)
		for _, dep := range task.DependsOn {
			if _, ok := e.tasks[dep]; !ok {
				return nil, fmt.Errorf("task %q: unknown dependency %q", id, dep)
			}
			e.children[dep] = append(e.children[dep], id)
		}
	}
	// Kahn's algorithm with lexical tie-breaking for deterministic scheduling.
	var ready []string
	for id, n := range indegree {
		if n == 0 {
			ready = append(ready, id)
		}
	}
	slices.Sort(ready)
	for len(ready) > 0 {
		id := ready[0]
		ready = ready[1:]
		e.order = append(e.order, id)
		for _, child := range e.children[id] {
			indegree[child]--
			if indegree[child] == 0 {
				ready = append(ready, child)
			}
		}
		slices.Sort(ready)
	}
	if len(e.order) != len(e.tasks) {
		return nil, errors.New("task dependency cycle")
	}
	return e, nil
}

// ClaimReady issues one lease for the next currently runnable task, in deterministic order.
func (e *Engine) ClaimReady() (Lease, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, id := range e.order {
		s := e.states[id]
		if s.status != Pending {
			continue
		}
		task := e.tasks[id]
		parents := make(map[string]Artifact, len(task.DependsOn))
		for _, dep := range task.DependsOn {
			p := e.states[dep]
			if p.status != Done || p.artifact == nil {
				break
			}
			parents[dep] = *p.artifact
		}
		if len(parents) != len(task.DependsOn) {
			continue
		}
		e.nextRun++
		s.status = Running
		s.activeRun = e.nextRun
		s.startedRevision = e.revision
		inputs := make(map[string]string, len(task.Inputs))
		for _, key := range task.Inputs {
			inputs[key] = e.requirements[key]
		}
		return Lease{WorkflowID: e.id, TaskID: id, Generation: s.generation, RunID: s.activeRun,
			Revision: e.revision, Requirements: inputs, Dependencies: parents}, nil
	}
	return Lease{}, ErrNotReady
}

func (e *Engine) valid(lease Lease) (*state, bool) {
	s, ok := e.states[lease.TaskID]
	return s, ok && lease.WorkflowID == e.id && s.status == Running &&
		s.activeRun == lease.RunID && s.generation == lease.Generation &&
		s.startedRevision == lease.Revision
}

// Complete accepts a result only if the task's generation and run still match.
// The digest is computed from engine-owned inputs, not caller-mutated lease maps.
func (e *Engine) Complete(lease Lease, output string) (Artifact, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	s, ok := e.valid(lease)
	if !ok {
		return Artifact{}, ErrStale
	}
	task := e.tasks[lease.TaskID]
	inputs := map[string]string{}
	parents := map[string]string{}
	for _, key := range task.Inputs {
		inputs[key] = e.requirements[key]
	}
	for _, dep := range task.DependsOn {
		p := e.states[dep]
		if p.status != Done || p.artifact == nil {
			return Artifact{}, ErrStale
		}
		parents[dep] = p.artifact.Digest
	}
	content, err := json.Marshal(struct {
		Task    string
		Version string
		Inputs  map[string]string
		Parents map[string]string
		Output  string
	}{task.ID, task.Version, inputs, parents, output})
	if err != nil {
		return Artifact{}, err
	}
	sum := sha256.Sum256(content)
	a := Artifact{TaskID: task.ID, Digest: hex.EncodeToString(sum[:]), Output: output,
		Generation: s.generation, StartedRevision: s.startedRevision}
	s.status = Done
	s.artifact = &a
	s.activeRun = 0
	return a, nil
}

// Fail records a failed current attempt. It never implicitly retries.
func (e *Engine) Fail(lease Lease) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	s, ok := e.valid(lease)
	if !ok {
		return ErrStale
	}
	s.status = Failed
	s.activeRun = 0
	return nil
}

// Retry enables another attempt; the previous execution lease stays invalid.
func (e *Engine) Retry(taskID string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	s, ok := e.states[taskID]
	if !ok || s.status != Failed {
		return ErrNotReady
	}
	s.status = Pending
	return nil
}

// Revise applies a trusted, explicit requirement patch with optimistic concurrency.
// Invalidation is the transitive closure of tasks consuming changed inputs.
func (e *Engine) Revise(expected uint64, patch map[string]string) (Revision, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if expected != e.revision {
		return Revision{}, ErrConflict
	}
	report := Revision{Before: e.revision, After: e.revision, Changed: []string{},
		Invalidated: []string{}, Preserved: []string{}, Interrupted: []string{}}
	for key, value := range patch {
		old, ok := e.requirements[key]
		if !ok {
			return Revision{}, fmt.Errorf("unknown requirement %q", key)
		}
		if value != old {
			report.Changed = append(report.Changed, key)
		}
	}
	slices.Sort(report.Changed)
	changed := map[string]bool{}
	for _, key := range report.Changed {
		changed[key] = true
		e.requirements[key] = patch[key]
	}
	if len(changed) > 0 {
		e.revision++
	}
	report.After = e.revision
	affected := map[string]bool{}
	// Topological order makes descendant invalidation linear in graph size.
	for _, id := range e.order {
		task := e.tasks[id]
		for _, key := range task.Inputs {
			if changed[key] {
				affected[id] = true
				break
			}
		}
		for _, dep := range task.DependsOn {
			if affected[dep] {
				affected[id] = true
				break
			}
		}
		if affected[id] {
			s := e.states[id]
			if s.status == Running {
				report.Interrupted = append(report.Interrupted, id)
			}
			s.generation++
			s.status = Pending
			s.artifact = nil
			s.activeRun = 0
			report.Invalidated = append(report.Invalidated, id)
		} else {
			report.Preserved = append(report.Preserved, id)
		}
	}
	return report, nil
}

// Snapshot returns copies, not mutable references to engine state.
func (e *Engine) Snapshot() Snapshot {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := Snapshot{WorkflowID: e.id, Revision: e.revision, Requirements: maps.Clone(e.requirements)}
	for _, id := range e.order {
		s := e.states[id]
		ts := TaskState{ID: id, Status: s.status, Generation: s.generation}
		if s.artifact != nil {
			cp := *s.artifact
			ts.Artifact = &cp
		}
		out.Tasks = append(out.Tasks, ts)
	}
	return out
}
