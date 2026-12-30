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
	"testing"

	"github.com/microbus-io/testarossa"
)

func TestFloat_Required(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		F float64 `dv8:"notzero"`
	}{
		F: 1.5,
	}
	err := Validate(nil, &x)
	assert.NoError(err)

	x.F = 0
	err = Validate(nil, &x)
	assert.Contains(err, "required")
}

func TestFloat_Pointer(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		F *float64 `dv8:"notzero"`
	}{}
	f := float64(1.5)
	x.F = &f
	err := Validate(nil, &x)
	assert.NoError(err)
	assert.Equal(float64(1.5), *x.F)

	x.F = nil
	err = Validate(nil, &x)
	assert.Contains(err, "required")
}

func TestFloat_Default(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		F float64 `dv8:"notzero,default=2.5"`
	}{
		F: 0,
	}
	err := Validate(nil, &x)
	assert.NoError(err)
	assert.Equal(2.5, x.F)

	x.F = 1.5
	err = Validate(nil, &x)
	assert.NoError(err)
	assert.Equal(1.5, x.F)
}

func TestFloat_Val(t *testing.T) {
	assert := testarossa.For(t)

	gte := struct {
		F float64 `dv8:"val>=2.5"`
	}{
		F: 0,
	}
	err := Validate(nil, &gte)
	assert.Contains(err, "greater")
	gte.F = 2.5
	err = Validate(nil, &gte)
	assert.NoError(err)

	gt := struct {
		F float64 `dv8:"val>2.5"`
	}{
		F: 2.5,
	}
	err = Validate(nil, &gt)
	assert.Contains(err, "greater")
	gt.F = 3.5
	err = Validate(nil, &gt)
	assert.NoError(err)

	lte := struct {
		F float64 `dv8:"val<=2.5"`
	}{
		F: 3.5,
	}
	err = Validate(nil, &lte)
	assert.Contains(err, "less")
	lte.F = 2.5
	err = Validate(nil, &lte)
	assert.NoError(err)

	lt := struct {
		F float64 `dv8:"val<2.5"`
	}{
		F: 2.5,
	}
	err = Validate(nil, &lt)
	assert.Contains(err, "less")
	lt.F = 1.5
	err = Validate(nil, &lt)
	assert.NoError(err)

	eq := struct {
		F float64 `dv8:"val==2.5"`
	}{
		F: 1.5,
	}
	err = Validate(nil, &eq)
	assert.Contains(err, "equal")
	eq.F = 2.5
	err = Validate(nil, &eq)
	assert.NoError(err)

	ne := struct {
		F float64 `dv8:"val!=2.5"`
	}{
		F: 2.5,
	}
	err = Validate(nil, &ne)
	assert.Contains(err, "equal")
	ne.F = 1.5
	err = Validate(nil, &ne)
	assert.NoError(err)

	bad := struct {
		F float64 `dv8:"val*=2.5"`
	}{
		F: 0,
	}
	err = Validate(nil, &bad)
	assert.Contains(err, "operator")
}

func TestFloat_Types(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		F32 float32 `dv8:"val>2.5"`
		F64 float64 `dv8:"val>2.5"`
	}{
		F32: 1.5,
		F64: 1.5,
	}
	err := Validate(nil, &x)
	assert.Error(err, "greater")

	x.F32 = 3.5
	x.F64 = 3.5
	err = Validate(nil, &x)
	assert.NoError(err)
}
