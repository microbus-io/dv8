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

func TestInt_Required(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		I int `dv8:"notzero"`
	}{
		I: 1,
	}
	err := Validate(nil, &x)
	assert.NoError(err)

	x.I = 0
	err = Validate(nil, &x)
	assert.Contains(err, "required")
}

func TestInt_Pointer(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		I *int `dv8:"notzero"`
	}{}
	i := 1
	x.I = &i
	err := Validate(nil, &x)
	assert.NoError(err)
	assert.Equal(1, *x.I)

	x.I = nil
	err = Validate(nil, &x)
	assert.Contains(err, "required")
}

func TestInt_Default(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		I int `dv8:"notzero,default=2"`
	}{
		I: 0,
	}
	err := Validate(nil, &x)
	assert.NoError(err)
	assert.Equal(2, x.I)

	x.I = 8
	err = Validate(nil, &x)
	assert.NoError(err)
	assert.Equal(8, x.I)
}

func TestInt_Val(t *testing.T) {
	assert := testarossa.For(t)

	gte := struct {
		I int `dv8:"val>=2"`
	}{
		I: 0,
	}
	err := Validate(nil, &gte)
	assert.Contains(err, "greater")
	gte.I = 2
	err = Validate(nil, &gte)
	assert.NoError(err)

	gt := struct {
		I int `dv8:"val>2"`
	}{
		I: 2,
	}
	err = Validate(nil, &gt)
	assert.Contains(err, "greater")
	gt.I = 3
	err = Validate(nil, &gt)
	assert.NoError(err)

	lte := struct {
		I int `dv8:"val<=2"`
	}{
		I: 3,
	}
	err = Validate(nil, &lte)
	assert.Contains(err, "less")
	lte.I = 2
	err = Validate(nil, &lte)
	assert.NoError(err)

	lt := struct {
		I int `dv8:"val<2"`
	}{
		I: 2,
	}
	err = Validate(nil, &lt)
	assert.Contains(err, "less")
	lt.I = 1
	err = Validate(nil, &lt)
	assert.NoError(err)

	eq := struct {
		I int `dv8:"val==2"`
	}{
		I: 1,
	}
	err = Validate(nil, &eq)
	assert.Contains(err, "equal")
	eq.I = 2
	err = Validate(nil, &eq)
	assert.NoError(err)

	ne := struct {
		I int `dv8:"val!=2"`
	}{
		I: 2,
	}
	err = Validate(nil, &ne)
	assert.Contains(err, "equal")
	ne.I = 1
	err = Validate(nil, &ne)
	assert.NoError(err)

	bad := struct {
		I int `dv8:"val*=2"`
	}{
		I: 0,
	}
	err = Validate(nil, &bad)
	assert.Contains(err, "operator")
}

func TestInt_Types(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		I   int   `dv8:"val>2"`
		I8  int8  `dv8:"val>2"`
		I16 int16 `dv8:"val>2"`
		I32 int32 `dv8:"val>2"`
		I64 int64 `dv8:"val>2"`
	}{
		I:   0,
		I8:  0,
		I16: 0,
		I32: 0,
		I64: 0,
	}
	err := Validate(nil, &x)
	assert.Error(err, "greater")

	x.I = 3
	x.I8 = 3
	x.I16 = 3
	x.I32 = 3
	x.I64 = 3
	err = Validate(nil, &x)
	assert.NoError(err)
}

func TestInt_PrimitiveType(t *testing.T) {
	assert := testarossa.For(t)

	type Primitive int
	x := struct {
		I Primitive `dv8:"val>2"`
	}{
		I: 1,
	}
	err := Validate(nil, &x)
	assert.Error(err, "greater")

	x.I = 3
	err = Validate(nil, &x)
	assert.NoError(err)
}

type Month int

func (m Month) Validate() error {
	if int(m) >= 1 && int(m) <= 12 {
		return nil
	}
	return errors.New("invalid value")
}

func TestInt_Validator(t *testing.T) {
	assert := testarossa.For(t)

	jan := Month(1)
	err := Validate(nil, &jan)
	assert.NoError(err)

	bad := Month(13)
	err = Validate(nil, &bad)
	assert.Contains(err, "invalid value")
}
