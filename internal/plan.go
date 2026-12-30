/*
Copyright 2023-2026 Microbus LLC and various contributors
Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

	http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package internal

import (
	"context"
	"fmt"
	"reflect"
	"strconv"
	"sync"
	"time"
	"unsafe"
)

var (
	timeType     = reflect.TypeFor[time.Time]()
	durationType = reflect.TypeFor[time.Duration]()
)

// step is one compiled validation action, executed against a value.
type step func(r *run, refVal reflect.Value) error

// run is the state of a single call to Validate.
type run struct {
	ctx     context.Context
	inMap   bool           // The value was read from a map that can be written to
	visited map[visit]bool // Lazily created
}

// visit identifies data that was reached by reference under a given plan.
type visit struct {
	plan *plan
	ptr  unsafe.Pointer
	len  int
	cap  int
}

// enter indicates if the data has yet to be validated under the plan, and marks it as validated.
func (r *run) enter(p *plan, refVal reflect.Value) bool {
	v := visit{plan: p}
	switch refVal.Kind() {
	case reflect.Slice:
		v.len, v.cap = refVal.Len(), refVal.Cap()
	case reflect.Pointer, reflect.Map:
	default:
		return true
	}
	v.ptr = refVal.UnsafePointer()
	if v.ptr == nil {
		return true
	}
	if r.visited[v] {
		return false
	}
	if r.visited == nil {
		r.visited = map[visit]bool{}
	}
	r.visited[v] = true
	return true
}

// plan is the compiled validation of a type under a set of incoming directives.
// Directive parsing happens once, at compile time; each step captures its pre-parsed operands.
type plan struct {
	steps     []step
	building  bool
	recursive bool                         // The plan may lead back to itself, so the data may be cyclic
	readOnly  bool                         // The value is, or is part of, a map key
	changes   []func(v reflect.Value) bool // Each tells if the plan may change the value
}

// willChange declares that a directive may change the value. It is an error if the value is read-only.
func (p *plan) willChange(d string) error {
	if p.readOnly {
		return fmt.Errorf("%w: '%s' cannot change the key of a map", ErrDirective, d)
	}
	p.changes = append(p.changes, func(reflect.Value) bool { return true })
	return nil
}

// includes declares that the value of another plan is part of the value of this plan.
func (p *plan) includes(part *plan, mayChange func(refVal reflect.Value) bool) {
	// It is yet unknown if a plan that is still being built may change its value
	if part.building || len(part.changes) > 0 {
		p.changes = append(p.changes, mayChange)
	}
}

// mayChange indicates if executing the plan may change the value itself, as opposed to data that it refers to.
func (p *plan) mayChange(refVal reflect.Value) bool {
	for _, c := range p.changes {
		if c(refVal) {
			return true
		}
	}
	return false
}

// execute runs the plan's steps in order, stopping at the first error.
func (p *plan) execute(r *run, refVal reflect.Value) error {
	if p.recursive && !r.enter(p, refVal) {
		return nil
	}
	for _, s := range p.steps {
		err := s(r, refVal)
		if err != nil {
			return err
		}
	}
	return nil
}

// isEmpty indicates that the plan has no effect and can be pruned by its caller.
// A plan still being built (a recursive type mid-compilation) is conservatively considered non-empty.
func (p *plan) isEmpty() bool {
	return !p.building && len(p.steps) == 0
}

// planKey identifies a plan node by the type it validates and the directives incoming from its use site.
type planKey struct {
	refType  reflect.Type
	tags     string
	readOnly bool
}

// planResult caches the outcome of compiling a root type: its plan, or the directive error that failed it.
type planResult struct {
	plan *plan
	err  error
}

var cachedPlans sync.Map // reflect.Type -> *planResult

// planOf returns the compiled execution plan of a root type, checking directive validity on first use.
// The result is cached per type.
func planOf(refType reflect.Type) (*plan, error) {
	if refType == nil {
		return nil, nil
	}
	if cached, ok := cachedPlans.Load(refType); ok {
		result := cached.(*planResult)
		return result.plan, result.err
	}
	p, err := planner{}.plan(refType, nil, false)
	cachedPlans.Store(refType, &planResult{p, err})
	return p, err
}

// planner builds the plans of a root type and of the types nested in it.
type planner map[planKey]*plan

// plan compiles the plan of a type under a set of incoming directives. The error wraps ErrDirective if any of them is
// malformed or not applicable to the type. A read-only value is a map key, or part of one.
// Plans are memoized to close cycles in recursive types: the plan is registered before its steps are built,
// and steps reference sub-plans by pointer.
func (pr planner) plan(refType reflect.Type, tags []string, readOnly bool) (*plan, error) {
	key := planKey{refType, tagsKey(tags), readOnly}
	if p, ok := pr[key]; ok {
		if p.building || p.recursive {
			// All plans being built lead to this one
			for _, ancestor := range pr {
				if ancestor.building {
					ancestor.recursive = true
				}
			}
		}
		return p, nil
	}
	p := &plan{building: true, readOnly: readOnly}
	pr[key] = p
	err := pr.compile(p, refType, tags)
	if err != nil {
		return nil, err
	}
	compileValidatorCall(p, refType, true)
	p.building = false
	return p, nil
}

// compile adds the steps of a type to its plan. Each directive must either be compiled or return an error.
func (pr planner) compile(p *plan, refType reflect.Type, tags []string) error {
	switch refType {
	case durationType:
		return compileDuration(p, refType, tags)
	case timeType:
		return compileTime(p, refType, tags)
	}
	switch refType.Kind() {
	case reflect.String:
		return compileString(p, refType, tags)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return compileInt(p, refType, tags)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return compileUint(p, refType, tags)
	case reflect.Float32, reflect.Float64:
		return compileFloat(p, refType, tags)
	case reflect.Bool:
		return compileBool(p, refType, tags)
	case reflect.Pointer:
		return pr.compilePointer(p, refType, tags)
	case reflect.Struct:
		return pr.compileStruct(p, refType, tags)
	case reflect.Map:
		return pr.compileMap(p, refType, tags)
	case reflect.Array, reflect.Slice:
		return pr.compileArray(p, refType, tags)
	default:
		return compileOther(p, refType, tags)
	}
}

// tagsKey encodes directives to a string that is unique to them.
func tagsKey(tags []string) string {
	var b []byte
	for _, t := range tags {
		b = strconv.AppendInt(b, int64(len(t)), 10)
		b = append(b, ':')
		b = append(b, t...)
	}
	return string(b)
}
