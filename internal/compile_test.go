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
	"errors"
	"testing"

	"github.com/microbus-io/testarossa"
)

func TestCompile_UnknownDirective(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		S string `dv8:"requird"`
	}{}
	err := Validate(nil, &x)
	assert.True(errors.Is(err, ErrDirective))
	assert.Contains(err, "unknown directive")
	assert.Contains(err, "requird")
	assert.Contains(err, "S: ")
}

func TestCompile_RequiredRetired(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		S string `dv8:"required"`
	}{}
	err := Validate(nil, &x)
	assert.True(errors.Is(err, ErrDirective))
	assert.Contains(err, "notzero")
}

func TestCompile_NotApplicable(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		I int `dv8:"trim"`
	}{}
	err := Validate(nil, &x)
	assert.True(errors.Is(err, ErrDirective))
	assert.Contains(err, "not applicable")

	y := struct {
		S string `dv8:"each len>0"`
	}{}
	err = Validate(nil, &y)
	assert.True(errors.Is(err, ErrDirective))
	assert.Contains(err, "arrays and maps")

	z := struct {
		A []int `dv8:"key val>0"`
	}{}
	err = Validate(nil, &z)
	assert.True(errors.Is(err, ErrDirective))
	assert.Contains(err, "maps")
}

func TestCompile_BadOperator(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		I int `dv8:"val*=2"`
	}{}
	err := Validate(nil, &x)
	assert.True(errors.Is(err, ErrDirective))
	assert.Contains(err, "operator")

	y := struct {
		S string `dv8:"len"`
	}{}
	err = Validate(nil, &y)
	assert.True(errors.Is(err, ErrDirective))
	assert.Contains(err, "incomplete")
}

func TestCompile_BadValue(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		I int `dv8:"val>abc"`
	}{}
	err := Validate(nil, &x)
	assert.True(errors.Is(err, ErrDirective))

	y := struct {
		B bool `dv8:"default=xyz"`
	}{}
	err = Validate(nil, &y)
	assert.True(errors.Is(err, ErrDirective))

	z := struct {
		B bool `dv8:"val>true"`
	}{}
	err = Validate(nil, &z)
	assert.True(errors.Is(err, ErrDirective))
	assert.Contains(err, "operator")
}

func TestCompile_BadRegexp(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		S string `dv8:"regexp ^[a-z$"`
	}{}
	err := Validate(nil, &x)
	assert.True(errors.Is(err, ErrDirective))
}

func TestCompile_OnMissingField(t *testing.T) {
	assert := testarossa.For(t)

	type inner struct {
		ID int
	}
	x := struct {
		N inner `dv8:"notzero,on Feild"`
	}{}
	err := Validate(nil, &x)
	assert.True(errors.Is(err, ErrDirective))
	assert.Contains(err, "Feild")
}

func TestCompile_OnAndDelegateTargets(t *testing.T) {
	assert := testarossa.For(t)

	// A directive inapplicable to the struct passes when its "on" target accepts it
	type inner struct {
		ID int
	}
	x := struct {
		N inner `dv8:"notzero,val>2,on ID"`
	}{
		N: inner{ID: 3},
	}
	err := Validate(nil, &x)
	assert.NoError(err)

	// Same via a delegate field
	type wrapper struct {
		Name string `dv8:"delegate"`
	}
	y := struct {
		W wrapper `dv8:"default=Unknown"`
	}{}
	err = Validate(nil, &y)
	assert.NoError(err)
	assert.Equal("Unknown", y.W.Name)

	// Without a delegate, the same directive is inapplicable
	type plain struct {
		Name string
	}
	z := struct {
		P plain `dv8:"default=Unknown"`
	}{}
	err = Validate(nil, &z)
	assert.True(errors.Is(err, ErrDirective))
	assert.Contains(err, "not applicable")
}

func TestCompile_NestedTypes(t *testing.T) {
	assert := testarossa.For(t)

	type deep struct {
		S string `dv8:"lenght>0"`
	}
	x := struct {
		M map[string][]*deep
	}{}
	err := Validate(nil, &x)
	assert.True(errors.Is(err, ErrDirective))
	assert.Contains(err, "M: ")
	assert.Contains(err, "S: ")
}

func TestCompile_Recursive(t *testing.T) {
	assert := testarossa.For(t)

	type node struct {
		Name string `dv8:"notzero"`
		Next *node
	}
	n := node{Name: "a", Next: &node{Name: "b"}}
	err := Validate(nil, &n)
	assert.NoError(err)
}

func TestCompile_EachKeyNesting(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		M map[string]map[string]int `dv8:"each key len>0,each each val>=0"`
	}{
		M: map[string]map[string]int{"a": {"b": 1}},
	}
	err := Validate(nil, &x)
	assert.NoError(err)

	y := struct {
		M map[string]map[string]int `dv8:"each key trim"`
	}{}
	err = Validate(nil, &y)
	assert.True(errors.Is(err, ErrDirective)) // Keys are read-only

	z := struct {
		M map[string][]int `dv8:"each key len>0"`
	}{}
	err = Validate(nil, &z)
	assert.True(errors.Is(err, ErrDirective))
	assert.Contains(err, "maps")
}
