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

func TestBool_Required(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		B bool `dv8:"notzero"`
	}{
		B: true,
	}
	err := Validate(nil, &x)
	assert.NoError(err)

	x.B = false
	err = Validate(nil, &x)
	assert.Contains(err, "required")
}

func TestBool_Pointer(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		B *bool `dv8:"notzero"`
	}{}
	flag := true
	x.B = &flag
	err := Validate(nil, &x)
	assert.NoError(err)
	assert.Equal(true, *x.B)

	x.B = nil
	err = Validate(nil, &x)
	assert.Contains(err, "required")
}

func TestBool_Default(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		B bool `dv8:"notzero,default=true"`
	}{
		B: false,
	}
	err := Validate(nil, &x)
	assert.NoError(err)
	assert.Equal(true, x.B)

	x.B = true
	err = Validate(nil, &x)
	assert.NoError(err)
	assert.Equal(true, x.B)
}

func TestBool_Val(t *testing.T) {
	assert := testarossa.For(t)

	eq := struct {
		B bool `dv8:"val==true"`
	}{
		B: false,
	}
	err := Validate(nil, &eq)
	assert.Contains(err, "equal")
	eq.B = true
	err = Validate(nil, &eq)
	assert.NoError(err)

	ne := struct {
		B bool `dv8:"val!=true"`
	}{
		B: true,
	}
	err = Validate(nil, &ne)
	assert.Contains(err, "equal")
	ne.B = false
	err = Validate(nil, &ne)
	assert.NoError(err)

	bad := struct {
		B bool `dv8:"val*=true"`
	}{
		B: true,
	}
	err = Validate(nil, &bad)
	assert.Contains(err, "operator")
}
