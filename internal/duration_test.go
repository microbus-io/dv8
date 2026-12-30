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
	"time"

	"github.com/microbus-io/testarossa"
)

func TestDuration_Required(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		D time.Duration `dv8:"notzero"`
	}{
		D: time.Second,
	}
	err := Validate(nil, &x)
	assert.NoError(err)

	x.D = 0
	err = Validate(nil, &x)
	assert.Contains(err, "required")
}

func TestDuration_Pointer(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		D *time.Duration `dv8:"notzero"`
	}{}
	dur := time.Second
	x.D = &dur
	err := Validate(nil, &x)
	assert.NoError(err)
	assert.Equal(time.Second, *x.D)

	x.D = nil
	err = Validate(nil, &x)
	assert.Contains(err, "required")
}

func TestDuration_Default(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		D time.Duration `dv8:"notzero,default=2s"`
	}{
		D: 0,
	}
	err := Validate(nil, &x)
	assert.NoError(err)
	assert.Equal(time.Second*2, x.D)

	x.D = time.Minute
	err = Validate(nil, &x)
	assert.NoError(err)
	assert.Equal(time.Minute, x.D)
}

func TestDuration_Val(t *testing.T) {
	assert := testarossa.For(t)

	gte := struct {
		D time.Duration `dv8:"val>=2s"`
	}{
		D: 0,
	}
	err := Validate(nil, &gte)
	assert.Contains(err, "greater")
	gte.D = time.Second * 2
	err = Validate(nil, &gte)
	assert.NoError(err)

	gt := struct {
		D time.Duration `dv8:"val>2s"`
	}{
		D: time.Second * 2,
	}
	err = Validate(nil, &gt)
	assert.Contains(err, "greater")
	gt.D = time.Second * 3
	err = Validate(nil, &gt)
	assert.NoError(err)

	lte := struct {
		D time.Duration `dv8:"val<=2s"`
	}{
		D: time.Second * 3,
	}
	err = Validate(nil, &lte)
	assert.Contains(err, "less")
	lte.D = time.Second * 2
	err = Validate(nil, &lte)
	assert.NoError(err)

	lt := struct {
		D time.Duration `dv8:"val<2s"`
	}{
		D: time.Second * 2,
	}
	err = Validate(nil, &lt)
	assert.Contains(err, "less")
	lt.D = time.Second * 1
	err = Validate(nil, &lt)
	assert.NoError(err)

	eq := struct {
		D time.Duration `dv8:"val==2s"`
	}{
		D: time.Second * 1,
	}
	err = Validate(nil, &eq)
	assert.Contains(err, "equal")
	eq.D = time.Second * 2
	err = Validate(nil, &eq)
	assert.NoError(err)

	ne := struct {
		D time.Duration `dv8:"val!=2s"`
	}{
		D: time.Second * 2,
	}
	err = Validate(nil, &ne)
	assert.Contains(err, "equal")
	ne.D = time.Second * 1
	err = Validate(nil, &ne)
	assert.NoError(err)

	bad := struct {
		D time.Duration `dv8:"val*=2s"`
	}{
		D: 0,
	}
	err = Validate(nil, &bad)
	assert.Contains(err, "operator")
}
