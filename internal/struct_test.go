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

func TestStruct_Required(t *testing.T) {
	assert := testarossa.For(t)

	type nested struct {
		I int
	}
	x := struct {
		N *nested `dv8:"notzero"`
	}{
		N: &nested{
			I: 5,
		},
	}
	// err := Validate(nil, &x)
	// assert.NoError(err)

	x.N = nil
	err := Validate(nil, &x)
	assert.Contains(err, "required")
}

func TestStruct_Pointer(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		S *struct{ I int } `dv8:"notzero"`
	}{}
	s := struct{ I int }{I: 1}
	x.S = &s
	err := Validate(nil, &x)
	assert.NoError(err)

	x.S.I = 0
	err = Validate(nil, &x)
	assert.Contains(err, "required")

	x.S = nil
	err = Validate(nil, &x)
	assert.Contains(err, "required")
}

func TestStruct_Nesting(t *testing.T) {
	assert := testarossa.For(t)

	type nested struct {
		I int `dv8:"notzero"`
	}
	x := struct {
		N *nested
	}{
		N: &nested{
			I: 5,
		},
	}
	err := Validate(nil, &x)
	assert.NoError(err)

	x.N.I = 0
	err = Validate(nil, &x)
	assert.Contains(err, "required")

	y := struct {
		N nested
	}{
		N: nested{
			I: 5,
		},
	}
	err = Validate(nil, &y)
	assert.NoError(err)

	y.N.I = 0
	err = Validate(nil, &x)
	assert.Contains(err, "required")
}

func TestStruct_On1(t *testing.T) {
	assert := testarossa.For(t)

	type child struct {
		I int
	}
	type parent struct {
		C *child `dv8:"notzero,val>2,on I"`
	}
	x := parent{
		C: &child{
			I: 1,
		},
	}
	err := Validate(nil, &x)
	assert.Error(err, "greater")

	x.C.I = 3
	err = Validate(nil, &x)
	assert.NoError(err)

	x.C.I = 0
	err = Validate(nil, &x)
	assert.Error(err, "required")

	x.C = nil
	err = Validate(nil, &x)
	assert.Error(err, "required")
}

func TestStruct_On2(t *testing.T) {
	assert := testarossa.For(t)

	type Timestamp struct {
		time.Time
	}
	type Key struct {
		ID int
	}
	type Person struct {
		Name string
	}
	type MyData struct {
		K       Key       `dv8:"notzero,on ID"`
		Expires Timestamp `dv8:"notzero,on Time"`
		Owner   Person    `dv8:"default=Unknown,on Name"`
	}

	x := MyData{}
	err := Validate(nil, &x)
	assert.Error(err, "required")
	assert.Error(err, "K:")

	x.K.ID = 1
	err = Validate(nil, &x)
	assert.Error(err, "required")
	assert.Error(err, "Expires:")

	x.Expires.Time = time.Now()
	err = Validate(nil, &x)
	assert.NoError(err)
	assert.Equal("Unknown", x.Owner.Name)
}

func TestStruct_Main(t *testing.T) {
	assert := testarossa.For(t)

	type Timestamp struct {
		time.Time `dv8:"delegate"`
	}
	type Key struct {
		ID int `dv8:"delegate"`
	}
	type Person struct {
		Name string `dv8:"delegate"`
	}
	type MyData struct {
		K       Key       `dv8:"notzero"`
		Expires Timestamp `dv8:"notzero"`
		Owner   Person    `dv8:"default=Unknown"`
	}

	x := MyData{}
	err := Validate(nil, &x)
	assert.Error(err, "required")
	assert.Error(err, "K:")

	x.K.ID = 1
	err = Validate(nil, &x)
	assert.Error(err, "required")
	assert.Error(err, "Expires:")

	x.Expires.Time = time.Now()
	err = Validate(nil, &x)
	assert.NoError(err)
	assert.Equal("Unknown", x.Owner.Name)
}

type SmallRect struct {
	W int `dv8:"val>=0"`
	H int `dv8:"val>=0"`
}

func (r SmallRect) Validate() error {
	if r.H*r.W > 100 {
		return errors.New("too big")
	}
	return nil
}

func TestStruct_Validator(t *testing.T) {
	assert := testarossa.For(t)

	small := SmallRect{W: 5, H: 5}
	err := Validate(nil, small)
	assert.NoError(err)

	big := SmallRect{W: 50, H: 50}
	err = Validate(nil, big)
	assert.Contains(err, "too big")
}

func TestStruct_ValidatorOfAnonymous(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		SmallRect
	}{
		SmallRect{W: 50, H: 50},
	}
	err := Validate(nil, x)
	assert.Contains(err, "too big")
}
