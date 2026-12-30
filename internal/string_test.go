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

func TestString_Required(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		S string `dv8:"notzero"`
	}{
		S: "Foo",
	}
	err := Validate(nil, &x)
	assert.NoError(err)

	x.S = ""
	err = Validate(nil, &x)
	assert.Contains(err, "required")
}

func TestString_Pointer(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		S *string `dv8:"notzero"`
	}{}
	s := "foo"
	x.S = &s
	err := Validate(nil, &x)
	assert.NoError(err)
	assert.Equal("foo", *x.S)

	x.S = nil
	err = Validate(nil, &x)
	assert.Contains(err, "required")
}

func TestString_Default(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		S string `dv8:"notzero,default=Foo"`
	}{
		S: "",
	}
	err := Validate(nil, &x)
	assert.NoError(err)
	assert.Equal("Foo", x.S)

	x.S = "Foo"
	err = Validate(nil, &x)
	assert.NoError(err)
	assert.Equal("Foo", x.S)
}

func TestString_LenMulti(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		S string `dv8:"len>2,len<=8"`
	}{
		S: "",
	}
	err := Validate(nil, &x)
	assert.Contains(err, "greater")

	x.S = "12"
	err = Validate(nil, &x)
	assert.Contains(err, "greater")

	x.S = "123"
	err = Validate(nil, &x)
	assert.NoError(err)

	x.S = "12345678"
	err = Validate(nil, &x)
	assert.NoError(err)

	x.S = "123456789"
	err = Validate(nil, &x)
	assert.Contains(err, "less")
}

func TestString_Len(t *testing.T) {
	assert := testarossa.For(t)

	gte := struct {
		S string `dv8:"len>=2"`
	}{
		S: "",
	}
	err := Validate(nil, &gte)
	assert.Contains(err, "greater")
	gte.S = "12"
	err = Validate(nil, &gte)
	assert.NoError(err)

	gt := struct {
		S string `dv8:"len>2"`
	}{
		S: "12",
	}
	err = Validate(nil, &gt)
	assert.Contains(err, "greater")
	gt.S = "123"
	err = Validate(nil, &gt)
	assert.NoError(err)

	lte := struct {
		S string `dv8:"len<=2"`
	}{
		S: "123",
	}
	err = Validate(nil, &lte)
	assert.Contains(err, "less")
	lte.S = "12"
	err = Validate(nil, &lte)
	assert.NoError(err)

	lt := struct {
		S string `dv8:"len<2"`
	}{
		S: "12",
	}
	err = Validate(nil, &lt)
	assert.Contains(err, "less")
	lt.S = "1"
	err = Validate(nil, &lt)
	assert.NoError(err)

	eq := struct {
		S string `dv8:"len==2"`
	}{
		S: "123",
	}
	err = Validate(nil, &eq)
	assert.Contains(err, "equal")
	eq.S = "12"
	err = Validate(nil, &eq)
	assert.NoError(err)

	ne := struct {
		S string `dv8:"len!=2"`
	}{
		S: "12",
	}
	err = Validate(nil, &ne)
	assert.Contains(err, "equal")
	ne.S = "1"
	err = Validate(nil, &ne)
	assert.NoError(err)

	bad := struct {
		S string `dv8:"len*=2"`
	}{
		S: "",
	}
	err = Validate(nil, &bad)
	assert.Contains(err, "operator")
}

func TestString_Trim(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		S string `dv8:"len>2,trim"`
	}{
		S: "  ",
	}

	err := Validate(nil, &x)
	assert.Error(err, "length")
	assert.Equal("", x.S)

	x.S = "  Foo  "
	err = Validate(nil, &x)
	assert.NoError(err)
	assert.Equal("Foo", x.S)
}

func TestString_NoTrim(t *testing.T) {
	assert := testarossa.For(t)

	// Not trimming is the default
	x := struct {
		S string `dv8:"len>=7"`
	}{
		S: "  Foo  ",
	}
	err := Validate(nil, &x)
	assert.NoError(err)
	assert.Equal("  Foo  ", x.S)
}

func TestString_Val(t *testing.T) {
	assert := testarossa.For(t)

	gte := struct {
		S string `dv8:"val>=2"`
	}{
		S: "",
	}
	err := Validate(nil, &gte)
	assert.Contains(err, "greater")
	gte.S = "2"
	err = Validate(nil, &gte)
	assert.NoError(err)

	gt := struct {
		S string `dv8:"val>2"`
	}{
		S: "2",
	}
	err = Validate(nil, &gt)
	assert.Contains(err, "greater")
	gt.S = "21"
	err = Validate(nil, &gt)
	assert.NoError(err)

	lte := struct {
		S string `dv8:"val<=2"`
	}{
		S: "21",
	}
	err = Validate(nil, &lte)
	assert.Contains(err, "less")
	lte.S = "2"
	err = Validate(nil, &lte)
	assert.NoError(err)

	lt := struct {
		S string `dv8:"val<2"`
	}{
		S: "2",
	}
	err = Validate(nil, &lt)
	assert.Contains(err, "less")
	lt.S = "19"
	err = Validate(nil, &lt)
	assert.NoError(err)

	eq := struct {
		S string `dv8:"val==2"`
	}{
		S: "1",
	}
	err = Validate(nil, &eq)
	assert.Contains(err, "equal")
	eq.S = "2"
	err = Validate(nil, &eq)
	assert.NoError(err)

	ne := struct {
		S string `dv8:"val!=2"`
	}{
		S: "2",
	}
	err = Validate(nil, &ne)
	assert.Contains(err, "equal")
	ne.S = "1"
	err = Validate(nil, &ne)
	assert.NoError(err)

	bad := struct {
		S string `dv8:"val*=2"`
	}{
		S: "",
	}
	err = Validate(nil, &bad)
	assert.Contains(err, "operator")
}

func TestString_Regexp(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		S string `dv8:"trim,regexp ^[A-Z]*$"`
	}{
		S: " Foo ",
	}
	err := Validate(nil, &x)
	assert.Contains(err, "pattern")

	x.S = " FOO "
	err = Validate(nil, &x)
	assert.NoError(err)
	assert.Equal("FOO", x.S)
}

func TestString_EscapedComma(t *testing.T) {
	assert := testarossa.For(t)

	// Go's tag syntax consumes one level of escaping, so \\, in source reaches dv8 as \,
	x := struct {
		S string `dv8:"notzero,regexp ^[0-9]{2\\,4}$"`
	}{
		S: "123",
	}
	err := Validate(nil, &x)
	assert.NoError(err)

	x.S = "12345"
	err = Validate(nil, &x)
	assert.Contains(err, "pattern")

	x.S = ""
	err = Validate(nil, &x)
	assert.Contains(err, "required")

	y := struct {
		S string `dv8:"oneof a\\,b|c"`
	}{
		S: "a,b",
	}
	err = Validate(nil, &y)
	assert.NoError(err)

	y.S = "a"
	err = Validate(nil, &y)
	assert.Contains(err, "one of")
}

func TestString_RegexpBackslash(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		S string `dv8:"regexp ^\\.$"`
	}{
		S: "m",
	}
	err := Validate(nil, &x)
	assert.Contains(err, "pattern")

	x.S = "."
	err = Validate(nil, &x)
	assert.NoError(err)
	assert.Equal(".", x.S)
}

func TestString_EscapedQuote(t *testing.T) {
	assert := testarossa.For(t)

	// Go's tag syntax unescapes \" to a literal quote in the directive's value
	x := struct {
		S string `dv8:"notzero,regexp ^\"[a-z]+\"$"`
	}{
		S: `"abc"`,
	}
	err := Validate(nil, &x)
	assert.NoError(err)

	x.S = "abc"
	err = Validate(nil, &x)
	assert.Contains(err, "pattern")
}

func TestString_LiteralBackslash(t *testing.T) {
	assert := testarossa.For(t)

	// Go's tag syntax unescapes \\\\ to \\, which the regexp matches as a literal backslash.
	// The backslash is not followed by a comma, so it does not act as a dv8 escape.
	x := struct {
		S string `dv8:"regexp ^\\\\$,notzero"`
	}{
		S: `\`,
	}
	err := Validate(nil, &x)
	assert.NoError(err)

	x.S = "m"
	err = Validate(nil, &x)
	assert.Contains(err, "pattern")

	x.S = ""
	err = Validate(nil, &x)
	assert.Contains(err, "required")
}

func TestString_ToLower(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		S string `dv8:"tolower,default=foo"`
	}{
		S: "",
	}
	err := Validate(nil, &x)
	assert.NoError(err)
	assert.Equal("foo", x.S)

	x.S = "FOO"
	err = Validate(nil, &x)
	assert.NoError(err)
	assert.Equal("foo", x.S)
}

func TestString_ToUpper(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		S string `dv8:"toupper,default=FOO"`
	}{
		S: "",
	}
	err := Validate(nil, &x)
	assert.NoError(err)
	assert.Equal("FOO", x.S)

	x.S = "foo"
	err = Validate(nil, &x)
	assert.NoError(err)
	assert.Equal("FOO", x.S)
}

func TestString_OneOf(t *testing.T) {
	assert := testarossa.For(t)

	x := struct {
		S string `dv8:"oneof Sun|Mon|Tue|Wed|Thu|Fri|Sat"`
	}{
		S: "Foo",
	}
	err := Validate(nil, &x)
	assert.Contains(err, "one of")

	x.S = "Mon"
	err = Validate(nil, &x)
	assert.NoError(err)

	x.S = ""
	err = Validate(nil, &x)
	assert.Contains(err, "one of")

	y := struct {
		S string `dv8:"oneof |A|B|C"`
	}{
		S: "",
	}
	err = Validate(nil, &y)
	assert.NoError(err)
}
