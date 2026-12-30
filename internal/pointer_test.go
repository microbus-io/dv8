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
	"time"

	"github.com/microbus-io/testarossa"
)

type BigRect struct {
	W int `dv8:"val>=0"`
	H int `dv8:"val>=0"`
}

func (r *BigRect) Validate() error {
	if r.H*r.W < 100 {
		return errors.New("too small")
	}
	return nil
}

func TestPointer_Validator(t *testing.T) {
	assert := testarossa.For(t)

	small := BigRect{W: 5, H: 5}
	err := Validate(nil, &small)
	assert.Contains(err, "too small")

	big := BigRect{W: 50, H: 50}
	err = Validate(nil, &big)
	assert.NoError(err)
}

func TestPointer_ValidatorOfAnonymous(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		*BigRect
	}{
		&BigRect{W: 5, H: 5},
	}
	err := Validate(nil, x)
	assert.Contains(err, "too small")
}

func TestPointer_Default(t *testing.T) {
	assert := testarossa.For(t)

	type data struct {
		I *int           `dv8:"default=1,val>=0"`
		U *uint          `dv8:"default=1"`
		F *float64       `dv8:"default=1.5"`
		B *bool          `dv8:"default=true"`
		S *string        `dv8:"toupper,default=ca"`
		D *time.Duration `dv8:"default=1s"`
		T *time.Time     `dv8:"default=2024-01-02T03:04:05Z"`
		Z *int           `dv8:"default=0"`
		P **int          `dv8:"default=7"`
	}

	// Nil is replaced
	var x data
	err := Validate(nil, &x)
	if !assert.NoError(err) {
		return
	}
	assert.Equal(1, *x.I)
	assert.Equal(uint(1), *x.U)
	assert.Equal(1.5, *x.F)
	assert.Equal(true, *x.B)
	assert.Equal("CA", *x.S) // Case folding applies to the default, as in a plain string
	assert.Equal(time.Second, *x.D)
	assert.Equal(2024, x.T.Year())
	assert.Equal(0, *x.Z)
	assert.Equal(7, **x.P)

	// Explicit zeros are kept
	var zeroPtr = new(int)
	x = data{
		I: new(int), U: new(uint), F: new(float64), B: new(bool), S: new(string),
		D: new(time.Duration), T: new(time.Time), Z: new(int), P: &zeroPtr,
	}
	err = Validate(nil, &x)
	assert.NoError(err)
	assert.Equal(0, *x.I)
	assert.Equal(uint(0), *x.U)
	assert.Equal(0.0, *x.F)
	assert.Equal(false, *x.B)
	assert.Equal("", *x.S)
	assert.Equal(time.Duration(0), *x.D)
	assert.True(x.T.IsZero())
	assert.Equal(0, **x.P)

	// Other values are checked
	n := -5
	err = Validate(nil, &data{I: &n})
	assert.Contains(err, "greater than or equal to 0")

	// Nil can only be replaced by reference
	err = Validate(nil, data{})
	assert.Contains(err, "by reference")
}

func TestPointer_DefaultIsChecked(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		I *int `dv8:"default=1,val>=2"`
	}{}
	err := Validate(nil, &x)
	assert.Contains(err, "greater than or equal to 2")

	y := struct {
		I *int `dv8:"default=1,notzero"`
		J *int `dv8:"default=1,notnil"`
	}{}
	err = Validate(nil, &y)
	assert.NoError(err)
	*y.I = 0
	err = Validate(nil, &y)
	assert.Contains(err, "non-zero value is required")
}

func TestPointer_DefaultInContainers(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		A []*int          `dv8:"each default=3"`
		M map[string]*int `dv8:"each default=3"`
	}{
		A: []*int{nil, new(int)},
		M: map[string]*int{"nil": nil, "zero": new(int)},
	}
	err := Validate(nil, &x)
	if assert.NoError(err) {
		assert.Equal(3, *x.A[0])
		assert.Equal(0, *x.A[1])
		assert.Equal(3, *x.M["nil"])
		assert.Equal(0, *x.M["zero"])
	}
}

func TestPointer_DefaultOfStruct(t *testing.T) {
	assert := testarossa.For(t)

	type person struct {
		Name string
	}
	type wrapper struct {
		Name string `dv8:"delegate"`
	}
	x := struct {
		P *person  `dv8:"default=Unknown,on Name"`
		W *wrapper `dv8:"default=Unknown"`
	}{}
	err := Validate(nil, &x)
	assert.NoError(err)
	assert.True(x.P == nil)
	assert.True(x.W == nil)

	x.P = &person{}
	x.W = &wrapper{}
	err = Validate(nil, &x)
	assert.NoError(err)
	assert.Equal("Unknown", x.P.Name)
	assert.Equal("Unknown", x.W.Name)
}

func TestPointer_NotNil(t *testing.T) {
	assert := testarossa.For(t)

	type person struct {
		Name string
	}
	type data struct {
		I *int           `dv8:"notnil,val>=0"`
		P *person        `dv8:"notnil"`
		A []int          `dv8:"notnil"`
		M map[string]int `dv8:"notnil"`
		X any            `dv8:"notnil"`
		E []*int         `dv8:"each notnil"`
	}
	valid := func() data {
		return data{I: new(int), P: &person{}, A: []int{}, M: map[string]int{}, X: 0}
	}

	// Zero values are accepted
	x := valid()
	err := Validate(nil, &x)
	assert.NoError(err)

	for name, clear := range map[string]func(d *data){
		"I: ": func(d *data) { d.I = nil },
		"P: ": func(d *data) { d.P = nil },
		"A: ": func(d *data) { d.A = nil },
		"M: ": func(d *data) { d.M = nil },
		"X: ": func(d *data) { d.X = nil },
		"E: ": func(d *data) { d.E = []*int{nil} },
	} {
		x := valid()
		clear(&x)
		err := Validate(nil, &x)
		assert.Contains(err, name)
		assert.Contains(err, "value is required")
	}

	// The value is still checked
	x = valid()
	*x.I = -1
	err = Validate(nil, &x)
	assert.Contains(err, "greater than or equal to 0")
}

func TestPointer_NotNilNotApplicable(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		I int `dv8:"notnil"`
	}{}
	err := Validate(nil, &x)
	assert.True(errors.Is(err, ErrDirective))
	assert.Contains(err, "not applicable")

	y := struct {
		A []int `dv8:"each notnil"`
	}{}
	err = Validate(nil, &y)
	assert.True(errors.Is(err, ErrDirective))
}

func TestPointer_NotZeroUnchanged(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		I *int `dv8:"notzero"`
	}{}
	err := Validate(nil, &x)
	assert.Contains(err, "value is required")
	x.I = new(int)
	err = Validate(nil, &x)
	assert.Contains(err, "non-zero value is required")
}
