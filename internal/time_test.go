/*
Copyright 2023-2024 Microbus LLC and various contributors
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

func TestTime_Required(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		T time.Time `dv8:"notzero"`
	}{
		T: time.Now(),
	}
	err := Validate(nil, &x)
	assert.NoError(err)

	x.T = time.Time{}
	err = Validate(nil, &x)
	assert.Contains(err, "required")
}

func TestTime_Pointer(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		T *time.Time `dv8:"notzero"`
	}{}
	now := time.Now()
	x.T = &now
	err := Validate(nil, &x)
	assert.NoError(err)
	assert.Equal(now, *x.T)

	x.T = nil
	err = Validate(nil, &x)
	assert.Contains(err, "required")
}

func TestTime_Default(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		T time.Time `dv8:"notzero,default=2006-01-02"`
	}{
		T: time.Time{},
	}
	err := Validate(nil, &x)
	assert.NoError(err)
	assert.Equal(mustParseTime("2006-01-02"), x.T)

	x.T = mustParseTime("2023-01-01")
	err = Validate(nil, &x)
	assert.NoError(err)
	assert.Equal(mustParseTime("2023-01-01"), x.T)
}

func TestTime_Val(t *testing.T) {
	assert := testarossa.For(t)

	gte := struct {
		T time.Time `dv8:"val>=2006-01-02T15:04:05"`
	}{
		T: mustParseTime("2006-01-02"),
	}
	err := Validate(nil, &gte)
	assert.Contains(err, "later")
	gte.T = mustParseTime("2006-01-02T15:04:05")
	err = Validate(nil, &gte)
	assert.NoError(err)

	gt := struct {
		T time.Time `dv8:"val>2006-01-02T15:04:05"`
	}{
		T: mustParseTime("2006-01-02T15:04:05"),
	}
	err = Validate(nil, &gt)
	assert.Contains(err, "later")
	gt.T = mustParseTime("2006-01-03")
	err = Validate(nil, &gt)
	assert.NoError(err)

	lte := struct {
		T time.Time `dv8:"val<=2006-01-02T15:04:05"`
	}{
		T: mustParseTime("2006-01-03"),
	}
	err = Validate(nil, &lte)
	assert.Contains(err, "earlier")
	lte.T = mustParseTime("2006-01-02T15:04:05")
	err = Validate(nil, &lte)
	assert.NoError(err)

	lt := struct {
		T time.Time `dv8:"val<2006-01-02T15:04:05"`
	}{
		T: mustParseTime("2006-01-02T15:04:05"),
	}
	err = Validate(nil, &lt)
	assert.Contains(err, "earlier")
	lt.T = mustParseTime("2006-01-02")
	err = Validate(nil, &lt)
	assert.NoError(err)

	eq := struct {
		T time.Time `dv8:"val==2006-01-02T15:04:05"`
	}{
		T: mustParseTime("2006-01-02"),
	}
	err = Validate(nil, &eq)
	assert.Contains(err, "equal")
	eq.T = mustParseTime("2006-01-02T15:04:05")
	err = Validate(nil, &eq)
	assert.NoError(err)

	ne := struct {
		T time.Time `dv8:"val!=2006-01-02T15:04:05"`
	}{
		T: mustParseTime("2006-01-02T15:04:05"),
	}
	err = Validate(nil, &ne)
	assert.Contains(err, "equal")
	ne.T = mustParseTime("2006-01-02")
	err = Validate(nil, &ne)
	assert.NoError(err)

	bad := struct {
		T time.Time `dv8:"val*=2006-01-02T15:04:05"`
	}{
		T: mustParseTime("2006-01-02"),
	}
	err = Validate(nil, &bad)
	assert.Contains(err, "operator")
}
