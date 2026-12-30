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
	"net/http"
	"testing"
	"time"

	"github.com/microbus-io/errors"
	"github.com/microbus-io/testarossa"
)

// picky is a validator with a pointer receiver that rejects negative numbers.
type picky struct {
	X     int
	Calls int
}

func (p *picky) Validate(ctx context.Context) error {
	p.Calls++
	if p.X < 0 {
		return errors.New("negative")
	}
	return nil
}

// Picky is the exported equivalent of picky, for embedding.
type Picky struct {
	X int
}

func (p *Picky) Validate() error {
	if p.X < 0 {
		return errors.New("negative")
	}
	return nil
}

// ownPicky declares a method of its own despite embedding a validator.
type ownPicky struct {
	*Picky
}

func (o ownPicky) Validate() error {
	return errors.New("own")
}

// genericPicky is a generic type that declares a method of its own despite embedding a validator.
type genericPicky[T any] struct {
	*Picky
	V T
}

func (o *genericPicky[T]) Validate() error {
	return errors.New("own")
}

type deepPicky struct {
	Middle
}

type Middle struct {
	*Picky
}

func TestGraph_UnexportedFields(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		err error
		a   any
		v   picky
		p   *picky
		n   struct{ X int } `dv8:"notzero"`
		i   int             `dv8:"val>0"`
	}{err: errors.New("x"), a: &picky{}, p: &picky{}, i: 1}
	x.n.X = 1
	assert.NoError(Validate(nil, &x))
	assert.NoError(Validate(nil, x))
	x.i = 0
	assert.Contains(Validate(nil, &x), "greater than")
	x.i, x.n.X = 1, 0
	assert.Contains(Validate(nil, &x), "required")

	// Unsupported operations are bugs in the program
	s := struct {
		s string `dv8:"trim"`
	}{" x "}
	err := Validate(nil, &s)
	assert.Contains(err, "unexported")
	assert.Equal(http.StatusInternalServerError, errors.StatusCode(err))
	d := struct {
		t time.Time `dv8:"notzero"`
	}{time.Now()}
	assert.Contains(Validate(nil, &d), "unexported")
}

func TestGraph_NilValidators(t *testing.T) {
	assert := testarossa.For(t)

	assert.NoError(Validate(nil, (*picky)(nil)))
	assert.NoError(Validate(nil, struct{ P *picky }{}))
	assert.NoError(Validate(nil, map[string]*picky{"x": nil}))
	assert.NoError(Validate(nil, &struct{ A any }{(*picky)(nil)}))
	assert.NoError(Validate(nil, &struct{ V Validator }{}))
	assert.NoError(Validate(nil, &struct{ Validator }{}))

	// Methods promoted from a nil embedded pointer
	assert.NoError(Validate(nil, &struct{ *Picky }{}))
	assert.NoError(Validate(nil, struct{ *Picky }{}))
	assert.NoError(Validate(nil, &deepPicky{}))
	assert.Contains(Validate(nil, &struct{ *Picky }{&Picky{X: -1}}), "negative")
	assert.Contains(Validate(nil, &deepPicky{Middle{&Picky{X: -1}}}), "negative")

	// A type's own method is called even if an embedded pointer is nil
	assert.Contains(Validate(nil, &ownPicky{}), "own")
	assert.Contains(Validate(nil, ownPicky{}), "own")
	assert.Contains(Validate(nil, &genericPicky[int]{}), "own")
}

func TestGraph_Recursive(t *testing.T) {
	assert := testarossa.For(t)

	type list []list
	assert.NoError(Validate(nil, &struct{ L list }{list{list{}}}))
	l := list{nil}
	l[0] = l
	assert.NoError(Validate(nil, l))

	type tree struct {
		X        int `dv8:"val>=0"`
		Parent   *tree
		Children []*tree
		Index    map[string]tree
	}
	root := &tree{Index: map[string]tree{}}
	root.Index["self"] = tree{Index: root.Index}
	for range 50 {
		root.Children = append(root.Children, &tree{Parent: root})
	}
	assert.NoError(Validate(nil, root))
	assert.NoError(Validate(nil, *root))
	root.Children[49].X = -1
	assert.Contains(Validate(nil, root), "Children: [49]: X: must be greater")

	// The cycle goes through a type that is compiled before the cycle closes
	a := &cycleA{}
	a.C = &cycleC{B: cycleB{A: a}}
	assert.NoError(Validate(nil, a))
}

type cycleA struct {
	B *cycleB
	C *cycleC
}
type cycleB struct{ A *cycleA }
type cycleC struct{ B cycleB }

func TestGraph_InterfaceValidators(t *testing.T) {
	assert := testarossa.For(t)

	bad := &picky{X: -1}
	assert.Contains(Validate(nil, &struct{ A any }{bad}), "negative")
	assert.Contains(Validate(nil, struct{ A any }{bad}), "negative")
	assert.Contains(Validate(nil, &struct{ A any }{*bad}), "negative")
	assert.Contains(Validate(nil, &struct{ V Validator }{bad}), "negative")
	assert.Contains(Validate(nil, []any{1, "x", nil, bad}), "[3]: negative")
	assert.Contains(Validate(nil, &struct{ M map[string]any }{map[string]any{"x": bad}}), "negative")

	// Changes made by the validator are kept
	x := struct{ A any }{picky{}}
	assert.NoError(Validate(nil, &x))
	assert.Equal(1, x.A.(picky).Calls)
}

func TestGraph_InterfaceDirectives(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		A any `dv8:"notzero"`
	}{}
	assert.Contains(Validate(nil, &x), "required")
	x.A = 0
	assert.NoError(Validate(nil, &x))
	assert.True(errors.Is(Validate(nil, &struct {
		A any `dv8:"requird"`
	}{}), ErrDirective))
	assert.True(errors.Is(Validate(nil, &struct {
		A any `dv8:"val>0"`
	}{}), ErrDirective))
}

func TestGraph_NotZeroOfOtherTypes(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		A [2]int `dv8:"notzero"`
	}{}
	assert.Contains(Validate(nil, &x), "required")
	x.A[1] = 1
	assert.NoError(Validate(nil, &x))
	y := struct {
		F func() `dv8:"notzero"`
	}{}
	assert.Contains(Validate(nil, &y), "required")
	y.F = func() {}
	assert.NoError(Validate(nil, &y))
	assert.Contains(Validate(nil, &struct {
		C complex128 `dv8:"notzero"`
	}{}), "required")
	assert.Contains(Validate(nil, &struct {
		C chan int `dv8:"notzero"`
	}{}), "required")
}

func TestGraph_ValidatorCalls(t *testing.T) {
	assert := testarossa.For(t)

	p := &picky{}
	assert.NoError(Validate(nil, p))
	assert.Equal(1, p.Calls)
	assert.Contains(Validate(nil, picky{X: -1}), "negative")
	assert.Contains(Validate(nil, map[string]picky{"x": {X: -1}}), "negative")
}

func TestFloat_Float32Precision(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		EQ float32 `dv8:"val==0.1"`
		LE float32 `dv8:"val<=0.1"`
		GE float32 `dv8:"val>=0.7"`
		BG float32 `dv8:"val<=1e300"`
	}{0.1, 0.1, 0.7, 1}
	assert.NoError(Validate(nil, &x))
	assert.Error(Validate(nil, &struct {
		F float32 `dv8:"val<0.1"`
	}{0.1}))
}

func TestCompile_DefaultOutOfRange(t *testing.T) {
	assert := testarossa.For(t)

	assert.True(errors.Is(Validate(nil, &struct {
		I int8 `dv8:"default=300"`
	}{}), ErrDirective))
	assert.True(errors.Is(Validate(nil, &struct {
		U *uint8 `dv8:"default=256"`
	}{}), ErrDirective))
	assert.True(errors.Is(Validate(nil, &struct {
		F float32 `dv8:"default=1e300"`
	}{}), ErrDirective))
	x := struct {
		I int8 `dv8:"default=-128"`
	}{}
	assert.NoError(Validate(nil, &x))
	assert.Equal(int8(-128), x.I)
}

type badTagInside struct{}

func (badTagInside) Validate() error {
	return Validate(nil, &struct {
		A int `dv8:"requird"`
	}{})
}

type byValueInside struct{}

func (byValueInside) Validate() error {
	return Validate(nil, struct {
		S string `dv8:"trim"`
	}{" x "})
}

func TestStatus_BugInsideCustomValidate(t *testing.T) {
	assert := testarossa.For(t)

	err := Validate(nil, &badTagInside{})
	assert.True(errors.Is(err, ErrDirective))
	assert.Equal(http.StatusInternalServerError, errors.StatusCode(err))
	err = Validate(nil, &byValueInside{})
	assert.Contains(err, "by reference")
	assert.Equal(http.StatusInternalServerError, errors.StatusCode(err))
}

func TestCompile_SkippedField(t *testing.T) {
	assert := testarossa.For(t)

	assert.NoError(Validate(nil, &struct {
		A struct {
			B int `dv8:"requird"`
		} `dv8:"-"`
	}{}))
}

func TestStruct_RoutedConstraintsAfterMutations(t *testing.T) {
	assert := testarossa.For(t)

	type lower struct {
		Name string `dv8:"tolower,delegate"`
	}
	on := struct {
		W struct {
			Name string `dv8:"tolower"`
		} `dv8:"on Name,val==ABC"`
	}{}
	on.W.Name = "ABC"
	assert.Contains(Validate(nil, &on), "must equal")
	delegate := struct {
		W lower `dv8:"val==ABC"`
	}{lower{"ABC"}}
	assert.Contains(Validate(nil, &delegate), "must equal")
	fold := struct {
		W lower `dv8:"toupper,val==abc"`
	}{lower{"ABC"}}
	assert.NoError(Validate(nil, &fold))
	assert.Equal("abc", fold.W.Name)

	// The field's own default satisfies a routed constraint, and that of the use site takes precedence
	type def struct {
		Name string `dv8:"default=x,delegate"`
	}
	x := struct {
		A def `dv8:"notzero,len>0"`
		B def `dv8:"default=y"`
	}{}
	assert.NoError(Validate(nil, &x))
	assert.Equal("x", x.A.Name)
	assert.Equal("y", x.B.Name)
}

type selfPointer *selfPointer

func TestCompile_SelfPointer(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		P selfPointer
		Q selfPointer `dv8:"notzero"`
	}{}
	assert.Contains(Validate(nil, &x), "required")
	var p selfPointer
	p = &p
	x.P, x.Q = p, p
	assert.NoError(Validate(nil, &x))
}

// Counted counts the calls to its Validate method.
type Counted struct{ Calls int }

func (c *Counted) Validate() error {
	c.Calls++
	return nil
}

// ByValue is a validator with a value receiver.
type ByValue struct{}

func (ByValue) Validate(ctx context.Context) error {
	return nil
}

type counted struct{ Counted }

func TestGraph_PromotedValidatorCalls(t *testing.T) {
	assert := testarossa.For(t)

	c := &Counted{}
	assert.NoError(Validate(nil, &struct{ *Counted }{c}))
	assert.Equal(1, c.Calls)
	v := struct{ Counted }{}
	assert.NoError(Validate(nil, &v))
	assert.Equal(1, v.Calls)

	// The struct makes the call if the plan of the embedded field doesn't
	skipped := struct {
		*Counted `dv8:"-"`
	}{&Counted{}}
	assert.NoError(Validate(nil, &skipped))
	assert.Equal(1, skipped.Calls)
	unexported := struct{ counted }{}
	assert.NoError(Validate(nil, &unexported))
	assert.Equal(1, unexported.Calls)
	held := struct{ A any }{&struct{ *Counted }{&Counted{}}}
	assert.NoError(Validate(nil, &held))
	assert.Equal(1, held.A.(*struct{ *Counted }).Calls)

	// Typed nil in an embedded interface
	assert.NoError(Validate(nil, &struct{ Validator }{(*ByValue)(nil)}))
	assert.NoError(Validate(nil, &struct {
		Validator `dv8:"-"`
	}{(*ByValue)(nil)}))
}

func TestPlan_DistinctTags(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		A string "dv8:\"default=x\\x00notzero\""
		B string `dv8:"default=x,notzero"`
	}{}
	assert.NoError(Validate(nil, &x))
	assert.Equal("x\x00notzero", x.A)
	assert.Equal("x", x.B)
}

func TestPointer_NotNilPointee(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		S *[]string       `dv8:"notnil"`
		M *map[string]int `dv8:"notnil"`
		A *any            `dv8:"notnil"`
		P **int           `dv8:"notnil"`
	}{new([]string), new(map[string]int), new(any), new(*int)}
	assert.NoError(Validate(nil, &x))
	x.S = nil
	assert.Contains(Validate(nil, &x), "S: value is required")
}
