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
	"math"
	"net/http"
	"reflect"
	"testing"

	"github.com/microbus-io/errors"
	"github.com/microbus-io/testarossa"
)

func TestRouting_OnSkippedField(t *testing.T) {
	assert := testarossa.For(t)

	type child struct {
		N int `dv8:"val>abc"`
	}
	type parent struct {
		Child child `dv8:"-"`
	}
	assert.True(errors.Is(Validate(nil, &struct {
		P parent `dv8:"notzero,on Child"`
	}{}), ErrDirective))
	assert.NoError(Validate(nil, &struct{ P parent }{}))
}

func TestRouting_MapIsNotWritten(t *testing.T) {
	assert := testarossa.For(t)

	type item struct {
		S []int
		F func()
		A any
		N float64
		p *int
	}
	type data struct {
		M map[string]int  `dv8:"key len>0,each val>0"`
		T map[string]item `dv8:"each notzero"`
		A map[string]any
	}
	x := data{
		map[string]int{"a": 1, "b": 2},
		map[string]item{"a": {S: []int{1}, F: func() {}, A: 1}},
		map[string]any{"b": 1, "f": func() {}},
	}
	x.A["c"] = SmallRect{W: 1, H: 1}
	done := make(chan bool)
	go func() {
		// The race detector reports any write to the maps
		sum := 0
		for range 1000 {
			sum += x.M["a"] + len(x.T["a"].S)
			if x.A["b"] == nil || x.A["c"] == nil {
				sum++
			}
		}
		done <- sum > 0
	}()
	for range 1000 {
		assert.NoError(Validate(nil, &x))
	}
	<-done
}

// closure is a validator that replaces a function with another one of the same code.
type closure struct{ F func() int }

func (c *closure) Validate() error {
	c.F = newClosure(2)
	return nil
}

func newClosure(n int) func() int {
	return func() int { return n }
}

func TestRouting_MapChangesAreWritten(t *testing.T) {
	assert := testarossa.For(t)

	x := struct{ M map[string]closure }{map[string]closure{"a": {newClosure(1)}}}
	assert.NoError(Validate(nil, &x))
	assert.Equal(2, x.M["a"].F())
	y := struct{ M map[string]any }{map[string]any{"a": closure{newClosure(1)}}}
	assert.NoError(Validate(nil, &y))
	assert.Equal(2, y.M["a"].(closure).F())
}

func TestRouting_EmptyOperand(t *testing.T) {
	assert := testarossa.For(t)

	assert.True(errors.Is(Validate(nil, &struct {
		S string `dv8:"oneof "`
	}{}), ErrDirective))
	assert.True(errors.Is(Validate(nil, &struct {
		S string `dv8:"regexp "`
	}{}), ErrDirective))
}

func TestRouting_KeysAreReadOnly(t *testing.T) {
	assert := testarossa.For(t)

	isDirective := func(err error) {
		assert.True(errors.Is(err, ErrDirective))
		assert.Contains(err, "key of a map")
	}
	type name struct {
		S string `dv8:"trim"`
	}
	isDirective(Validate(nil, &struct {
		M map[string]int `dv8:"key trim"`
	}{}))
	isDirective(Validate(nil, &struct {
		M map[int]int `dv8:"key default=1"`
	}{}))
	isDirective(Validate(nil, &struct {
		M map[*int]int `dv8:"key default=1"`
	}{}))
	isDirective(Validate(nil, &struct{ M map[name]int }{}))
	isDirective(Validate(nil, &struct{ M map[[2]name]int }{}))

	// The same type is not read-only elsewhere, nor is data that a key points to
	n := &name{" x "}
	x := struct {
		N name
		M map[*name]name
	}{*n, map[*name]name{n: *n}}
	assert.NoError(Validate(nil, &x))
	assert.Equal("x", x.N.S)
	assert.Equal("x", x.M[n].S)
	assert.Equal("x", n.S)
	assert.Equal(1, len(x.M))

	// Keys are still checked, and changes made by their validators are discarded
	type key struct {
		ID int `dv8:"val>0"`
	}
	assert.Contains(Validate(nil, &struct{ M map[key]int }{map[key]int{{-1}: 1}}), "ID: must be greater")
	y := struct{ M map[picky]int }{map[picky]int{{X: 1}: 1}}
	assert.NoError(Validate(nil, &y))
	assert.Equal(1, y.M[picky{X: 1}])
	y.M = map[picky]int{{X: -1}: 1}
	assert.Contains(Validate(nil, &y), "negative")
}

func TestRouting_NaNKey(t *testing.T) {
	assert := testarossa.For(t)
	nan := math.NaN()

	// An entry can be checked
	x := struct {
		M map[float64]string `dv8:"key notzero,each len>0"`
	}{map[float64]string{nan: "x"}}
	assert.NoError(Validate(nil, &x))
	assert.Equal(1, len(x.M))
	x.M = map[float64]string{nan: ""}
	assert.Contains(Validate(nil, &x), "length")

	// An entry whose value may change is rejected before its validator is called
	y := struct {
		M map[float64]string `dv8:"each trim"`
	}{map[float64]string{nan: "x"}}
	err := Validate(nil, &y)
	assert.Contains(err, "NaN cannot be modified")
	assert.Equal(http.StatusBadRequest, errors.StatusCode(err))
	assert.Equal(1, len(y.M))
	z := struct{ M map[any]any }{map[any]any{nan: picky{}}}
	assert.Contains(Validate(nil, &z), "NaN cannot be modified")
	z.M = map[any]any{nan: 1}
	assert.NoError(Validate(nil, &z))
	assert.Equal(1, len(z.M))
}

func TestRouting_OneStep(t *testing.T) {
	assert := testarossa.For(t)

	isDirective := func(err error, msg string) {
		assert.True(errors.Is(err, ErrDirective))
		assert.Contains(err, msg)
	}
	type key struct {
		ID int `dv8:"delegate"`
	}
	type outer struct {
		K key `dv8:"delegate"`
	}
	type plain struct{ ID int }
	type holder struct{ K key }
	type embedded struct{ plain }
	type two struct {
		A int8  `dv8:"delegate"`
		B int16 `dv8:"delegate"`
	}
	type names struct {
		L []string `dv8:"delegate"`
	}

	// Elements that are wrappers
	x := struct {
		K []key       `dv8:"each notzero,each val<10"`
		M map[key]key `dv8:"key val>0,each val>0"`
		P *key        `dv8:"notnil"`
		N names       `dv8:"len>0"`
		O outer
	}{[]key{{1}}, map[key]key{{1}: {1}}, &key{}, names{[]string{"x"}}, outer{}}
	assert.NoError(Validate(nil, &x))
	x.K[0].ID = 0
	assert.Contains(Validate(nil, &x), "K: [0]: ID: ")
	x.K[0].ID = 1
	x.M = map[key]key{{0}: {1}}
	assert.Contains(Validate(nil, &x), "M: [{0}] key: ID: ")

	isDirective(Validate(nil, &struct {
		O outer `dv8:"notzero"`
	}{}), "more than one level")
	isDirective(Validate(nil, &struct {
		H holder `dv8:"val>0,on K"`
	}{}), "more than one level")
	isDirective(Validate(nil, &struct {
		K key `dv8:"val>0,on ID"`
	}{}), "delegate")
	isDirective(Validate(nil, &struct{ T two }{}), "more than one 'delegate'")
	isDirective(Validate(nil, &struct {
		H struct{ A, B int } `dv8:"val>0,on A,on B"`
	}{}), "more than one 'on'")
	isDirective(Validate(nil, &struct {
		E embedded `dv8:"val>0,on ID"`
	}{}), "promoted")
	isDirective(Validate(nil, &struct {
		P []plain `dv8:"each val>0,each on ID"`
	}{}), "prefixed")
	isDirective(Validate(nil, &struct {
		P map[plain]int `dv8:"key val>0,key on ID"`
	}{}), "prefixed")
	isDirective(Validate(nil, &struct {
		N names `dv8:"each len>0"`
	}{}), "arrays and maps")
	isDirective(Validate(nil, &struct {
		S []string `dv8:"each "`
	}{}), "incomplete")
	isDirective(Validate(nil, &struct {
		S []string `dv8:"each -"`
	}{}), "not applicable")

	// "on" does not go on to a field of the same name
	type code struct{ Code, Region string }
	y := struct {
		W struct{ Code code } `dv8:"notzero,on Code"`
	}{}
	assert.Contains(Validate(nil, &y), "W: Code: value is required")
	y.W.Code.Region = "us"
	assert.NoError(Validate(nil, &y))
}

func TestRouting_NotNil(t *testing.T) {
	assert := testarossa.For(t)

	type list struct {
		L []int `dv8:"delegate"`
	}
	p := &list{}
	x := struct {
		P1 *list  `dv8:"notnil"`
		P2 **list `dv8:"notnil"`
	}{&list{L: []int{}}, &p}
	assert.Contains(Validate(nil, &x), "P2: L: value is required")
	x.P2 = new(*list) // The routed field cannot be reached
	assert.Contains(Validate(nil, &x), "P2: value is required")
	p.L = []int{}
	x.P2 = &p
	assert.NoError(Validate(nil, &x))
	x.P1.L = nil
	assert.Contains(Validate(nil, &x), "P1: L: value is required")
}

func TestRouting_DefaultBeforeCaseFolding(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		A string   `dv8:"tolower,default=US"`
		B string   `dv8:"default=x,trim"`
		C []string `dv8:"each toupper,each tolower,each toupper"`
	}{B: "  ", C: []string{"x"}}
	assert.NoError(Validate(nil, &x))
	assert.Equal("us", x.A)
	assert.Equal("x", x.B)
	assert.Equal("X", x.C[0])
}

func TestRouting_NestedMaps(t *testing.T) {
	assert := testarossa.For(t)

	type item struct {
		S string `dv8:"default=x"`
	}
	assert.Contains(Validate(nil, map[string]item{"a": {}}), "by reference")
	assert.NoError(Validate(nil, map[string]item{"a": {S: "y"}}))
	m := map[string]item{"a": {}}
	assert.NoError(Validate(nil, &m))
	assert.Equal("x", m["a"].S)
	nested := map[string]map[string]item{"a": {"b": {}}}
	assert.NoError(Validate(nil, &nested))
	assert.Equal("x", nested["a"]["b"].S)
	array := map[string][1]item{"a": {}}
	assert.NoError(Validate(nil, &array))
	assert.Equal("x", array["a"][0].S)
	fill := struct {
		M map[string]*int `dv8:"each default=1"`
	}{map[string]*int{"a": nil}}
	assert.NoError(Validate(nil, &fill))
	assert.Equal(1, *fill.M["a"])
}

// hasher is embedded by an exported struct that is itself embedded.
type hasher struct{ Pw string }

func (h *hasher) Validate() error {
	if h.Pw == "" {
		return errors.New("no password")
	}
	h.Pw = "h(" + h.Pw + ")"
	return nil
}

type Creds struct{ hasher }

func TestRouting_PromotedThroughTwoLevels(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		Creds
		Email string
	}{Creds: Creds{hasher{"x"}}}
	assert.NoError(Validate(nil, &x))
	assert.Equal("h(x)", x.Pw)

	// The promoted method of an unexported embedded struct is not skipped
	assert.Contains(Validate(nil, &struct{ hasher }{}), "no password")
	assert.Contains(Validate(nil, &struct{ Creds }{}), "no password")
}

func TestRouting_OverlappingSlices(t *testing.T) {
	assert := testarossa.For(t)

	type node struct {
		X    int `dv8:"val>=0"`
		A, B []node
	}
	s := []node{{X: 1}, {X: -1}}
	assert.Contains(Validate(nil, &node{A: s[:1], B: s}), "B: [1]: X: ")
}

func TestRouting_RecursiveMaps(t *testing.T) {
	assert := testarossa.For(t)

	// The map is declared ahead of the field that makes the type change
	type tree struct {
		M map[string]tree
		S string `dv8:"trim"`
	}
	x := tree{M: map[string]tree{"a": {M: map[string]tree{"b": {S: " x "}}}}}
	assert.NoError(Validate(nil, &x))
	assert.Equal("x", x.M["a"].M["b"].S)
	x.M["self"] = tree{M: x.M, S: " y "}
	assert.NoError(Validate(nil, &x))
	assert.Equal("y", x.M["self"].S)

	// Whether an interface changes depends on what it holds
	type dynamic struct {
		A any
		M map[string]dynamic
	}
	y := dynamic{M: map[string]dynamic{}}
	y.M["self"] = dynamic{M: y.M, A: picky{}}
	assert.NoError(Validate(nil, &y))
	assert.Equal(1, y.M["self"].A.(picky).Calls)

	// A recursive type that only has checks is not written to
	type checked struct {
		X int `dv8:"val>0"`
		M map[string]checked
	}
	z := checked{X: 1, M: map[string]checked{"a": {X: 1, M: map[string]checked{"b": {X: 1}}}}}
	p, err := planOf(reflect.TypeOf(z))
	assert.NoError(err)
	assert.False(p.mayChange(reflect.ValueOf(z)))
	assert.False(p.mayChange(reflect.ValueOf(z.M["a"])))
	assert.NoError(Validate(nil, z))
}

// wrapsRecursive is the value of a map in a type that it contains.
type wrapsRecursive struct{ N recursiveNode }

// recursiveNode declares its map ahead of the field that makes the type change.
type recursiveNode struct {
	M map[string]wrapsRecursive
	A map[string][1]recursiveNode
	S string `dv8:"default=x"`
	P picky
}

func TestRouting_MapOfTypeBeingPlanned(t *testing.T) {
	assert := testarossa.For(t)

	x := recursiveNode{
		M: map[string]wrapsRecursive{"a": {}},
		A: map[string][1]recursiveNode{"a": {}},
	}
	assert.NoError(Validate(nil, &x))
	assert.Equal("x", x.M["a"].N.S)
	assert.Equal(1, x.M["a"].N.P.Calls)
	assert.Equal("x", x.A["a"][0].S)
	assert.Equal(1, x.A["a"][0].P.Calls)
}

func TestRouting_NestedMapIsNotWritten(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		M map[string]map[string]any `dv8:"each each notnil"`
	}{map[string]map[string]any{"a": {"b": 1}}}
	done := make(chan bool)
	go func() {
		// The race detector reports any write to the maps
		for range 1000 {
			_ = x.M["a"]["b"]
		}
		close(done)
	}()
	for range 1000 {
		assert.NoError(Validate(nil, &x))
	}
	<-done

	// Changing an inner map doesn't change the entry of the outer map
	y := struct {
		M map[float64]map[string]string `dv8:"each each trim"`
	}{map[float64]map[string]string{math.NaN(): {"a": " x "}}}
	assert.NoError(Validate(nil, &y))
	assert.Equal(1, len(y.M))
	for _, inner := range y.M {
		assert.Equal("x", inner["a"])
	}

	// Maps nested in data passed by value
	z := map[string]map[string]string{"a": {"b": " x "}}
	type nested struct {
		M map[string]map[string]string `dv8:"each each trim"`
	}
	assert.Contains(Validate(nil, nested{z}), "by reference")
	assert.Equal(" x ", z["a"]["b"])
	assert.NoError(Validate(nil, &nested{z}))
	assert.Equal("x", z["a"]["b"])

	// Maps that cannot be written to because the field is unexported
	u := struct {
		M map[string]struct {
			m map[string]string `dv8:"each trim"`
		}
	}{map[string]struct {
		m map[string]string `dv8:"each trim"`
	}{"a": {map[string]string{"b": " x "}}}}
	assert.Contains(Validate(nil, &u), "unexported")
}

func TestRouting_SelfPointerDirectives(t *testing.T) {
	assert := testarossa.For(t)

	assert.True(errors.Is(Validate(nil, &struct {
		P selfPointer `dv8:"trmi"`
	}{}), ErrDirective))
	assert.True(errors.Is(Validate(nil, &struct {
		P selfPointer `dv8:"val>0"`
	}{}), ErrDirective))
	assert.True(errors.Is(Validate(nil, &struct {
		P selfPointer `dv8:"default=1"`
	}{}), ErrDirective))
	assert.Contains(Validate(nil, &struct {
		P selfPointer `dv8:"notnil"`
	}{}), "required")
}

// capped is a recursive slice type that is limited in capacity.
type capped []capped

func (c capped) Validate() error {
	if cap(c) > 1 {
		return errors.New("too much capacity")
	}
	return nil
}

func TestRouting_SliceCapacity(t *testing.T) {
	assert := testarossa.For(t)

	c := make(capped, 1, 2)
	assert.Contains(Validate(nil, &struct{ A, B capped }{c[:1:1], c}), "B: too much capacity")
}

func TestRouting_EmptyDefaultTakesPrecedence(t *testing.T) {
	assert := testarossa.For(t)

	type wrapper struct {
		S string `dv8:"delegate,default=local"`
	}
	x := struct {
		A wrapper `dv8:"default="`
		B wrapper `dv8:"default=routed"`
		C wrapper
	}{}
	assert.NoError(Validate(nil, &x))
	assert.Equal("", x.A.S)
	assert.Equal("routed", x.B.S)
	assert.Equal("local", x.C.S)
}

func TestRouting_StringEndsUnchanged(t *testing.T) {
	assert := testarossa.For(t)

	// A value that ends up as it was needs no reference
	x := struct {
		S string `dv8:"tolower,toupper"`
	}{"ABC"}
	assert.NoError(Validate(nil, x))
	x.S = "abc"
	assert.Contains(Validate(nil, x), "by reference")
}

func TestRouting_OnWithoutDirectives(t *testing.T) {
	assert := testarossa.For(t)

	type plain struct{ ID int }
	assert.True(errors.Is(Validate(nil, &struct {
		P plain `dv8:"on ID"`
	}{}), ErrDirective))
}

// department and team lead to each other through maps, and only one of them has a directive that changes it.
type department struct {
	Teams map[string]team
	Name  string `dv8:"trim"`
	Head  picky
}
type team struct {
	Departments map[string]department
}

func TestRouting_MutuallyRecursiveMaps(t *testing.T) {
	assert := testarossa.For(t)

	leaf := func() map[string]department {
		return map[string]department{"b": {Name: " b "}}
	}
	check := func(d map[string]department) {
		assert.Equal("b", d["b"].Name)
		assert.Equal(1, d["b"].Head.Calls)
	}
	// The plans are built in a different order from each root type
	d := department{Teams: map[string]team{"t": {leaf()}}}
	assert.NoError(Validate(nil, &d))
	check(d.Teams["t"].Departments)
	m := map[string]department{"a": {Teams: map[string]team{"t": {leaf()}}}}
	assert.NoError(Validate(nil, &m))
	check(m["a"].Teams["t"].Departments)
	x := team{map[string]department{"a": {Teams: map[string]team{"t": {leaf()}}}}}
	assert.NoError(Validate(nil, &x))
	check(x.Departments["a"].Teams["t"].Departments)
	a := map[string][2]team{"x": {{}, {leaf()}}}
	assert.NoError(Validate(nil, &a))
	check(a["x"][1].Departments)
}

func TestRouting_DeeplyNestedMaps(t *testing.T) {
	assert := testarossa.For(t)

	type item struct {
		M map[string]string `dv8:"each trim"`
	}
	x := struct {
		A map[string]map[string]map[string]string `dv8:"each each each trim"`
		B map[string]item
		C map[string][2]item
	}{
		map[string]map[string]map[string]string{"a": {"b": {"c": " x "}}},
		map[string]item{"a": {map[string]string{"b": " x "}}},
		map[string][2]item{"a": {{}, {map[string]string{"b": " x "}}}},
	}
	assert.NoError(Validate(nil, &x))
	assert.Equal("x", x.A["a"]["b"]["c"])
	assert.Equal("x", x.B["a"].M["b"])
	assert.Equal("x", x.C["a"][1].M["b"])
}

func TestRouting_ArrayOfInterfacesInMap(t *testing.T) {
	assert := testarossa.For(t)

	x := map[string][2]any{"a": {1, picky{}}}
	assert.NoError(Validate(nil, &x))
	assert.Equal(1, x["a"][1].(picky).Calls)
}

func TestRouting_InterfaceByValue(t *testing.T) {
	assert := testarossa.For(t)

	assert.NoError(Validate(nil, struct{ A any }{picky{}}))
	assert.Contains(Validate(nil, struct{ A any }{picky{X: -1}}), "negative")
}

func TestRouting_KeyTypeUsedElsewhere(t *testing.T) {
	assert := testarossa.For(t)

	type name struct {
		S string `dv8:"trim"`
	}
	assert.Contains(Validate(nil, &struct {
		N name
		M map[name]int
	}{}), "key of a map")
	assert.Contains(Validate(nil, &struct {
		M map[name]int
		N name
	}{}), "key of a map")
}

func TestRouting_DestinationWithOwnRoute(t *testing.T) {
	assert := testarossa.For(t)

	type plain struct{ ID int }
	type holder struct {
		P plain `dv8:"val<10,on ID"`
	}
	assert.Contains(Validate(nil, &struct {
		H holder `dv8:"notzero,on P"`
	}{}), "more than one level")
	assert.NoError(Validate(nil, &struct{ H holder }{}))
}

func TestRouting_FirstDefaultPrevails(t *testing.T) {
	assert := testarossa.For(t)

	type count struct {
		N int `dv8:"default=1,delegate"`
	}
	x := struct {
		A count `dv8:"default=2"`
		B count
	}{}
	assert.NoError(Validate(nil, &x))
	assert.Equal(2, x.A.N)
	assert.Equal(1, x.B.N)
}
