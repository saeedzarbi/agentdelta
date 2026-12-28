package engine

import (
	"errors"
	"fmt"
	"math/rand"
	"reflect"
	"slices"
	"strconv"
	"testing"
)

func plan() Plan {
	return Plan{Requirements: map[string]string{"a": "old", "b": "unchanged"}, Tasks: []Task{
		{ID: "a", Version: "1", Inputs: []string{"a"}},
		{ID: "b", Version: "1", Inputs: []string{"b"}},
		{ID: "c", Version: "1", DependsOn: []string{"a"}},
		{ID: "d", Version: "1", DependsOn: []string{"b", "c"}},
	}}
}
func newEngine(t *testing.T, p Plan) *Engine {
	t.Helper()
	e, err := New(p)
	if err != nil {
		t.Fatal(err)
	}
	return e
}
func claim(t *testing.T, e *Engine, id string) Lease {
	t.Helper()
	l, err := e.ClaimReady()
	if err != nil || l.TaskID != id {
		t.Fatalf("claim %s: %+v %v", id, l, err)
	}
	return l
}
func complete(t *testing.T, e *Engine, l Lease) Artifact {
	t.Helper()
	a, err := e.Complete(l, l.TaskID)
	if err != nil {
		t.Fatal(err)
	}
	return a
}
func TestInvalidPlans(t *testing.T) {
	for _, tc := range []struct {
		name   string
		modify func(*Plan)
	}{
		{"empty", func(p *Plan) { p.Tasks = nil }},
		{"duplicate", func(p *Plan) { p.Tasks = append(p.Tasks, p.Tasks[0]) }},
		{"unknown input", func(p *Plan) { p.Tasks[0].Inputs = []string{"missing"} }},
		{"unknown dependency", func(p *Plan) { p.Tasks[0].DependsOn = []string{"missing"} }},
		{"cycle", func(p *Plan) { p.Tasks[0].DependsOn = []string{"d"} }},
		{"duplicate input", func(p *Plan) { p.Tasks[0].Inputs = []string{"a", "a"} }},
		{"duplicate dependency", func(p *Plan) { p.Tasks[2].DependsOn = []string{"a", "a"} }},
		{"missing version", func(p *Plan) { p.Tasks[0].Version = "" }},
		{"empty key", func(p *Plan) { p.Requirements[""] = "bad" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := plan()
			tc.modify(&p)
			if _, err := New(p); err == nil {
				t.Fatal("accepted invalid plan")
			}
		})
	}
}
func TestSelectiveRevision(t *testing.T) {
	e := newEngine(t, plan())
	a := claim(t, e, "a")
	b := claim(t, e, "b")
	complete(t, e, a)
	c := claim(t, e, "c")
	r, err := e.Revise(1, map[string]string{"a": "new"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(r.Invalidated, []string{"a", "c", "d"}) || !slices.Equal(r.Preserved, []string{"b"}) || !slices.Equal(r.Interrupted, []string{"c"}) {
		t.Fatalf("unexpected report %+v", r)
	}
	if _, err = e.Complete(c, "late"); !errors.Is(err, ErrStale) {
		t.Fatalf("late completion: %v", err)
	}
	if err = e.Fail(c); !errors.Is(err, ErrStale) {
		t.Fatalf("late failure: %v", err)
	}
	oldB := complete(t, e, b)
	if oldB.StartedRevision != 1 {
		t.Fatal("unaffected running lease changed")
	}
	next := claim(t, e, "a")
	if next.Requirements["a"] != "new" || next.Generation != 2 {
		t.Fatalf("bad new lease %+v", next)
	}
	complete(t, e, next)
	complete(t, e, claim(t, e, "c"))
	d := claim(t, e, "d")
	if d.Dependencies["b"].Digest != oldB.Digest {
		t.Fatal("lost preserved artifact")
	}
	complete(t, e, d)
	if _, err = e.ClaimReady(); !errors.Is(err, ErrNotReady) {
		t.Fatal(err)
	}
}
func TestRevisionAtomicity(t *testing.T) {
	e := newEngine(t, plan())
	before := e.Snapshot()
	if _, err := e.Revise(1, map[string]string{"a": "new", "missing": "x"}); err == nil {
		t.Fatal("unknown patch accepted")
	}
	if !reflect.DeepEqual(before, e.Snapshot()) {
		t.Fatal("partial patch")
	}
	r, err := e.Revise(1, map[string]string{"a": "old"})
	if err != nil || r.After != 1 || len(r.Invalidated) != 0 {
		t.Fatalf("bad noop %+v %v", r, err)
	}
	if _, err = e.Revise(2, map[string]string{"a": "new"}); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, e.Snapshot()) {
		t.Fatal("state changed")
	}
}
func TestRetryAndReplay(t *testing.T) {
	e := newEngine(t, plan())
	l := claim(t, e, "a")
	if err := e.Fail(l); err != nil {
		t.Fatal(err)
	}
	if err := e.Retry("a"); err != nil {
		t.Fatal(err)
	}
	next := claim(t, e, "a")
	if l.RunID == next.RunID {
		t.Fatal("reused attempt")
	}
	if _, err := e.Complete(l, "late"); !errors.Is(err, ErrStale) {
		t.Fatal(err)
	}
	complete(t, e, next)
	if _, err := e.Complete(next, "replay"); !errors.Is(err, ErrStale) {
		t.Fatal(err)
	}
	if err := e.Retry("a"); !errors.Is(err, ErrNotReady) {
		t.Fatal(err)
	}
	other := newEngine(t, plan())
	claim(t, other, "a")
	if _, err := other.Complete(l, "foreign"); !errors.Is(err, ErrStale) {
		t.Fatal(err)
	}
}
func TestCopies(t *testing.T) {
	p := plan()
	e := newEngine(t, p)
	p.Requirements["a"] = "mutated"
	p.Tasks[0].Inputs[0] = "b"
	l := claim(t, e, "a")
	if l.Requirements["a"] != "old" {
		t.Fatal("caller mutated engine")
	}
	l.Requirements["a"] = "tamper"
	a := complete(t, e, l)
	s := e.Snapshot()
	s.Requirements["a"] = "tamper"
	s.Tasks[0].Artifact.Output = "tamper"
	if e.Snapshot().Requirements["a"] != "old" || e.Snapshot().Tasks[0].Artifact.Output != a.Output {
		t.Fatal("snapshot mutation escaped")
	}
	reference := newEngine(t, plan())
	if complete(t, reference, claim(t, reference, "a")).Digest != a.Digest {
		t.Fatal("lease map influenced digest")
	}
}
func TestConcurrentRevisionAndCompletion(t *testing.T) {
	for i := 0; i < 100; i++ {
		e := newEngine(t, plan())
		l := claim(t, e, "a")
		start := make(chan struct{})
		done := make(chan error, 1)
		go func() { <-start; _, err := e.Complete(l, "old"); done <- err }()
		close(start)
		if _, err := e.Revise(1, map[string]string{"a": "new"}); err != nil {
			t.Fatal(err)
		}
		if err := <-done; err != nil && !errors.Is(err, ErrStale) {
			t.Fatal(err)
		}
		state := e.Snapshot().Tasks[0]
		if state.Status != Pending || state.Artifact != nil || state.Generation != 2 {
			t.Fatalf("old result survived %+v", state)
		}
	}
}
func runAll(t *testing.T, e *Engine) {
	t.Helper()
	for {
		l, err := e.ClaimReady()
		if errors.Is(err, ErrNotReady) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		// Deterministic worker dependent on its declared inputs and upstream content.
		output := l.TaskID
		for _, k := range []string{"a", "b"} {
			output += ":" + l.Requirements[k]
		}
		for _, id := range sortedKeys(l.Dependencies) {
			output += ":" + l.Dependencies[id].Digest
		}
		if _, err = e.Complete(l, output); err != nil {
			t.Fatal(err)
		}
	}
	for _, s := range e.Snapshot().Tasks {
		if s.Status != Done {
			t.Fatalf("not done: %v", s)
		}
	}
}
func sortedKeys(m map[string]Artifact) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
func TestRandomDAGAgainstFullRebuild(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	for n := 0; n < 100; n++ {
		p := Plan{Requirements: map[string]string{"a": "old", "b": "same"}}
		for i := 0; i < 30; i++ {
			task := Task{ID: fmt.Sprintf("t%02d", i), Version: "1"}
			if rng.Intn(5) == 0 {
				task.Inputs = append(task.Inputs, "a")
			}
			if rng.Intn(5) == 0 {
				task.Inputs = append(task.Inputs, "b")
			}
			for j := 0; j < i; j++ {
				if rng.Intn(12) == 0 {
					task.DependsOn = append(task.DependsOn, fmt.Sprintf("t%02d", j))
				}
			}
			p.Tasks = append(p.Tasks, task)
		}
		e := newEngine(t, p)
		runAll(t, e)
		r, err := e.Revise(1, map[string]string{"a": "new"})
		if err != nil {
			t.Fatal(err)
		}
		// Independent reachability oracle: repeated scans until closure.
		affected := map[string]bool{}
		for _, task := range p.Tasks {
			if slices.Contains(task.Inputs, "a") {
				affected[task.ID] = true
			}
		}
		for changed := true; changed; {
			changed = false
			for _, task := range p.Tasks {
				for _, d := range task.DependsOn {
					if affected[d] && !affected[task.ID] {
						affected[task.ID] = true
						changed = true
					}
				}
			}
		}
		if len(r.Invalidated) != len(affected) {
			t.Fatalf("case %d: closure mismatch", n)
		}
		for _, id := range r.Invalidated {
			if !affected[id] {
				t.Fatalf("unexpected invalidation %s", id)
			}
		}
		runAll(t, e)
		p.Requirements["a"] = "new"
		ref := newEngine(t, p)
		runAll(t, ref)
		a, b := e.Snapshot(), ref.Snapshot()
		for i := range a.Tasks {
			if a.Tasks[i].Artifact.Digest != b.Tasks[i].Artifact.Digest {
				t.Fatalf("case %d task %s differs from full rebuild", n, a.Tasks[i].ID)
			}
		}
	}
}
func BenchmarkRevise1000(b *testing.B) {
	p := Plan{Requirements: map[string]string{"a": "0"}}
	for i := 0; i < 1000; i++ {
		t := Task{ID: strconv.Itoa(i), Version: "1"}
		if i%10 == 0 {
			t.Inputs = []string{"a"}
		}
		p.Tasks = append(p.Tasks, t)
	}
	e, err := New(p)
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err = e.Revise(uint64(i+1), map[string]string{"a": strconv.Itoa(i + 1)}); err != nil {
			b.Fatal(err)
		}
	}
}
