# `DV8` - Data Validation for Golang

[![License Apache 2](https://img.shields.io/badge/License-Apache2-blue.svg)](https://www.apache.org/licenses/LICENSE-2.0)
[![Go](https://img.shields.io/badge/Go-1.27.3+-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Reference](https://pkg.go.dev/badge/github.com/microbus-io/dv8)](https://pkg.go.dev/github.com/microbus-io/dv8)
[![Test](https://github.com/microbus-io/dv8/actions/workflows/test.yaml/badge.svg?branch=main&event=push)](https://github.com/microbus-io/dv8/actions/workflows/test.yaml)
[![Vulnerabilities](https://github.com/microbus-io/dv8/actions/workflows/vulncheck.yaml/badge.svg?branch=main&event=push)](https://github.com/microbus-io/dv8/actions/workflows/vulncheck.yaml)
[![Discord](https://img.shields.io/badge/Discord-Join-5865F2?logo=discord&logoColor=white)](https://discord.gg/FAJHnGkNqJ)

## Overview

`DV8` validates the fields of a struct against the directives in their Go struct tags.
Its primary purpose is to validate data from an untrusted source, such as an end user.
It draws inspiration from [Pydantic](https://docs.pydantic.dev).

```go
type Person struct {
    First   string `dv8:"trim,notzero,len<=32"`
    Last    string `dv8:"notzero,len<=32"`
    Age     int    `dv8:"val>=0,val<=120"`
    State   string `dv8:"len==2,default=CA,toupper"`
    Zip     string `dv8:"notzero,regexp ^[0-9]{5}$"`
    Country string `dv8:"notzero,len==2,oneof US|MX,default=US,toupper"`
}

p := &Person{
    First:   " Julie",  // Trim whitespaces
    Last:    "Supercalifragilisticexpialidocious", // Enforce length limits
    State:   "",        // Set default to "CA"
    Age:     200,       // Enforce value constraints
    Zip:     "12x45",   // Enforce a regexp pattern
    Country: "USA",     // Check against a set of valid values
}

err := dv8.Validate(ctx, p)
if err != nil {
    return err
}
```

## Directives

`DV8` recognizes the following directives:

|Directive|Applicable types|Effect|
|---|---|---|
|`notzero`|`any`|Requires a value that is not the type's zero value: non-`nil` for slices, maps and interfaces, non-empty for strings, `true` for booleans. A pointer must be non-`nil` and point to a value that satisfies `notzero`|
|`notnil`|`*any`, `[]any`, `map[any]any`, `any`|Requires a non-`nil` value. Unlike `notzero`, a pointer to a zero value is accepted|
|`default`|`string`, `int`, `float`, `bool`, `time.Time`, `time.Duration`|Replaces a zero value with the default value. On a pointer to one of these types, replaces `nil` only (see below)|
|`val` with `==` or `!=`|`string`, `int`, `float`, `bool`, `time.Time`, `time.Duration`|Enforces an equality constraint on the value|
|`val` with `<=`, `<`, `>=` or `>`|`string`, `int`, `float`, `time.Time`, `time.Duration`|Enforces an ordering constraint on the value. Strings compare lexicographically, so `"9" > "10"`|
|`len` with `==`, `!=`, `<=`, `<`, `>=` or `>`|`string`, `[]any`, `map[any]any`|Enforces a constraint on the length of the string (in runes, not bytes), array or map. A `nil` slice or map has length 0, so use `notzero` to check for `nil`|
|`oneof`|`string`|Requires the string to be one of a set of values separated by a `\|`|
|`regexp`|`string`|Requires the string to match a regular expression|
|`each`|`[]any`, `map[any]any`|Applies the directive that follows it to each of the elements of the array, or values of the map, e.g. `each len>0` (see below)|
|`key`|`map[any]any`|Applies the directive that follows it to each of the keys of the map, e.g. `key len>0` (see below)|
|`on`|`struct`, `*struct`|Applies the directives to the named field of the struct (see below)|
|`delegate`|`any`|Applies the directives set on the parent struct to the field (see below)|
|`trim`|`string`|Trims leading and trailing whitespace before `default` is applied|
|`tolower`|`string`|Transforms the string to lowercase, including a `default` value|
|`toupper`|`string`|Transforms the string to uppercase, including a `default` value|
|`-`|`any`|Skips the field and stops recursion into nested fields. `on` cannot name a skipped field|

Separate directives with commas. To include a comma inside a directive's value, such as in a regular expression
quantifier or a `oneof` option, escape the comma with a backslash. Go's struct tag syntax consumes one level of
escaping, so write the escaped comma as `\\,` in the tag:

```go
type Card struct {
    Number string `dv8:"notzero,regexp ^[0-9]{13\\,19}$"`
}
```

## NaN and infinity

A floating point `NaN` fails all `val` constraints except `!=`. `NaN` is not a zero value, so it satisfies `notzero` and
is not replaced by `default`. A field without constraints accepts `NaN`.

The bounds of a `float32` are rounded to the nearest `float32`, so that `val<=0.1` accepts a field that is set to `0.1`.

To reject `NaN` without otherwise limiting the range, use infinity as the bound. Do not use `NaN` itself as the value of
a `val` directive on a float, because `DV8` rejects the directive as malformed.

```go
type Reading struct {
    // Any number, including infinity, but not NaN
    Raw   float64 `dv8:"val>=-Inf"`
    // Any finite number
    Value float64 `dv8:"val>-Inf,val<Inf"`
}
```

## Pointers

Use a pointer to tell a value that was not provided (`nil`) apart from an explicit zero.
When the pointer is `nil`, constraints such as `val` and `len` are skipped, so an optional field passes validation when
it is left out. Otherwise, the constraints are checked against the value that the pointer points to.

```go
type Page struct {
    // Optional: nil is set to 10, an explicit 0 is kept
    Limit  *int `dv8:"default=10,val>=0"`
    // Must be provided, 0 is allowed
    Offset *int `dv8:"notnil,val>=0"`
    // Must be provided and must not be 0
    Count  *int `dv8:"notzero"`
}
```

`DV8` applies `default` before it checks the constraints, so a pointer that `default` fills in satisfies `notnil`.
A `nil` pointer to a struct stays `nil`, even if `on` or `delegate` routes a `default` to one of the struct's fields.

## `on` and `delegate`

`on` and `delegate` both route the directives set on a struct to one of its fields. They are typically useful when the
struct is a thin wrapper around a single meaningful value. Declare the routing either where the wrapper is used (`on`)
or in the wrapper itself (`delegate`). `DV8` adds the routed directives to those that the field declares in its own tag,
as if they were all set on the field. If both set a `default`, the routed one takes precedence.

The `on` directive names the field of the struct that the directives apply to. Use `on` when you do not control the
definition of the struct and cannot add field tags to it.

```go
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
    // Require a Key with a non-zero ID
    Index   Key       `dv8:"notzero,on ID"`
    // Require a Timestamp with a non-zero Time 
    Expires Timestamp `dv8:"notzero,on Time"`
    // Set default Name of Person to "Unknown"
    Owner   Person    `dv8:"default=Unknown,on Name"`
}
```

The `delegate` directive marks the field that receives the directives set on the struct itself. Use `delegate` when you
control the definition of the struct and can edit its field tags.

```go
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
    // Require a Key with a non-zero ID
    Index   Key       `dv8:"notzero"`
    // Require a Timestamp with a non-zero Time 
    Expires Timestamp `dv8:"notzero"`
    // Set default Name of Person to "Unknown"
    Owner   Person    `dv8:"default=Unknown"`
}
```

Directives are routed to one field, one level down. The following are therefore rejected as malformed:

- More than one `on` in a tag, more than one `delegate` in a struct, or an `on` that is set on a struct with a
  `delegate`
- Directives routed to a struct that routes them further
- `on` that names a field promoted from an embedded struct
- `on` without any other directive to apply to the field
- `each` and `key` directives set on a wrapper, and `on` prefixed by `each` or `key`

For anything more elaborate, implement the `Validator` interface. You can still use wrappers as the elements of an array
or map: if `Key` has a `delegate`, `each notzero` on a `[]Key` requires each `Key` to have a non-zero `ID`.

## Arrays and maps

Directives set on an array or map apply to the array or map itself.
To apply a directive to each of the elements of an array or the values of a map, prefix it with `each`.
To apply a directive to each of the keys of a map, prefix it with `key`.
If the elements, values or keys are structs, their own field tags are always checked.

The keys of a map are read-only. `DV8` rejects directives that would change a key, such as `key trim`, or a `default` on
a field of a struct that is used as a key. A custom `Validate` method of a key is called on a copy, and must not modify
data that the key points to.

If a directive or a custom `Validate` method may change the values of a map, `DV8` writes the values back to the map. Do
not read such a map from another goroutine while you validate it. A map that is only checked is never written to. If the
key of an entry contains `NaN`, validation fails if the entry's value may change, because Go cannot update such an
entry.

Combine prefixes to reach into nested containers: `each each len>0` reaches the strings of a `[][]string`, and
`each key len>0` reaches the keys of the inner maps of a `[]map[string]int`.

```go
type Group struct {
    // The array must not be empty, and each of its (string) elements is limited in length
    Names []string `dv8:"len>0,each len>0,each len<=32"`
}
g := Group{
    Names: []string{"John", "Paul", ""},
}
err := dv8.Validate(ctx, &g)
if err != nil {
    return err // Names: [2]: length must be greater than 0
}
```

```go
type Directory struct {
    // Keys must be non-empty and each (string) value is limited in length
    Index map[string]string `dv8:"key len>0,each len>0,each len<=32"`
}
d := Directory{
    Index: map[string]string{
        "john": "John",
        "paul": "Paul",
        "geo":  "",
    },
}
err := dv8.Validate(ctx, &d)
if err != nil {
    return err // Index: [geo]: length must be greater than 0
}
```

## Order of validation

`DV8` first changes a value with `trim`, `default`, and `tolower` or `toupper`, in this order, and then checks the
constraints. It validates the fields of a struct in order, and calls the struct's own `Validate` method last.

Each field is checked when it is visited. If two fields point to the same value, directives of the later field can
change the value after the earlier field was checked.

## `Validator` interface

The `Validator` interface enables types to define custom validations.
`DV8` calls `Validate(ctx)` on any type in the object graph that implements the `Validator` interface,
and treats any error that it returns as a validation error.
The method receives the context that you pass to `dv8.Validate`, or `context.Background` if you pass `nil`.

```go
type Validator interface {
    Validate(ctx context.Context) error
}
```

```go
type Rect struct {
    Top    int `dv8:"val>=0"`
    Left   int `dv8:"val>=0"`
    Right  int `dv8:"val>=0"`
    Bottom int `dv8:"val>=0"`
}
func (r *Rect) Validate(ctx context.Context) error {
    if r.Left >= r.Right {
        return errors.New("right must be greater than left")
    }
    if r.Top >= r.Bottom {
        return errors.New("bottom must be greater than top")
    }
    return nil
}
```

To support types that were not written for `DV8`, a `Validate() error` method without parameters works too.
Both variants share the method name `Validate`, so a type can implement only one of them.

`DV8` does not call the method on a `nil` pointer or on an unexported field. If you pass data by value, a method with a
pointer receiver is called on a copy, so any changes that it makes are lost.

If a field is an interface, `DV8` calls the `Validate` method of the value that it holds, but does not check the `dv8`
tags of that value. The only directives that apply to the field itself are `notzero` and `notnil`, which both require
the interface to be non-`nil`.

## Error attribution

Validation errors are created with the [`microbus-io/errors`](https://github.com/microbus-io/errors) package and
carry an HTTP status code, which tells invalid data apart from a bug in the program:

- `400 Bad Request` if the data is invalid, whether it fails a directive or is rejected by a custom `Validate` method
- `500 Internal Server Error` if a directive is malformed, or if a directive has to modify data that was not passed by
  reference

To choose a different status code, return an error that carries it from your custom `Validate` method, such as
`errors.New("forbidden", http.StatusForbidden)`. A status code of 500 is replaced with 400, unless `DV8` itself set it.

If you map errors to HTTP responses, you can therefore return validation errors as they are. To read the status code of
an error, use `errors.StatusCode(err)`.

## Strict directives and `Compile`

`DV8` checks the directives of a type once, the first time that it validates the type. Validation fails with an error
that wraps `dv8.ErrDirective` if a directive is any of the following:

- Misspelled, such as `requird`
- Not applicable to the type of the field, such as `trim` on an `int`
- Malformed in its operator or value, such as `len*=2` or `val>abc`
- A `default` that is out of range for the type of the field, such as `default=300` on an `int8`
- A `regexp` whose regular expression does not compile
- An `on` that names a field that does not exist

To tell a bug in the tags apart from invalid data, match the error with `errors.Is`:

```go
err := dv8.Validate(ctx, &in)
if errors.Is(err, dv8.ErrDirective) {
    // a bug in the struct tags, not bad input
}
```

To find broken directives before any data arrives, call `Compile` when your program starts. `Compile` accepts
sample values or `reflect.Type`s, and also checks the types nested in them:

```go
err := dv8.Compile(CreateIn{}, UpdateIn{}, DeleteIn{})
if err != nil {
    log.Fatal(err)
}
```

## `DV8`, so your data doesn't!

The name `DV8` is a play on both `D`ata `V`alid`ate` and `deviate`.

## Legal

`DV8` is released by `Microbus LLC` under the [Apache 2.0 license](http://www.apache.org/licenses/LICENSE-2.0).
