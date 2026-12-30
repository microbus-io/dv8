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
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

// programError is the error of a bug in the program, as opposed to invalid data.
type programError string

func (e programError) Error() string {
	return string(e)
}

// ErrDirective indicates a malformed or misapplied dv8 directive: a bug in the tag, not in the data.
var ErrDirective error = programError("malformed directive")

// Compile validates the dv8 directives declared on a type, recursing into nested types,
// and builds its cached execution plan. Errors wrap ErrDirective. The result is cached per type.
func Compile(refType reflect.Type) error {
	_, err := planOf(refType)
	return err
}

// errInapplicable creates the error of a directive that the type does not support.
func errInapplicable(d string, refType reflect.Type) error {
	if d == "required" {
		return fmt.Errorf("%w: 'required' was replaced by 'notzero'", ErrDirective)
	}
	if strings.HasPrefix(d, "len") || strings.HasPrefix(d, "val") {
		_, _, err := splitOpValue(d, 3)
		if err != nil {
			return err
		}
	}
	dir := parseDirective(d)
	if len(dir.Prefixes) > 0 {
		if dir.Prefixes[0] == "each" {
			return fmt.Errorf("%w: 'each' applies only to arrays and maps", ErrDirective)
		}
		return fmt.Errorf("%w: 'key' applies only to maps", ErrDirective)
	}
	switch dir.Name {
	case "":
		return fmt.Errorf("%w: incomplete directive", ErrDirective)
	case "on":
		return fmt.Errorf("%w: 'on' applies only to structs", ErrDirective)
	case "notzero", "notnil", "trim", "tolower", "toupper", "len", "val", "oneof", "regexp", "default", "delegate", "-":
		return fmt.Errorf("%w: '%s' is not applicable to %s", ErrDirective, d, refType)
	}
	return fmt.Errorf("%w: unknown directive '%s'", ErrDirective, d)
}

// splitOpValue splits a comparison directive such as "val>=2" into its operator and value.
func splitOpValue(d string, prefixLen int) (operator string, value string, err error) {
	if len(d) <= prefixLen+1 {
		return "", "", fmt.Errorf("%w: incomplete directive '%s'", ErrDirective, d)
	}
	operator = d[prefixLen : prefixLen+1]
	value = d[prefixLen+1:]
	if d[prefixLen+1] == '=' {
		operator += "="
		value = d[prefixLen+2:]
	}
	switch operator {
	case "<", "<=", ">", ">=", "==", "!=":
	default:
		return "", "", fmt.Errorf("%w: unsupported operator '%s'", ErrDirective, operator)
	}
	if value == "" {
		return "", "", fmt.Errorf("%w: incomplete directive '%s'", ErrDirective, d)
	}
	return operator, value, nil
}

// lenConstraint parses a "len" directive to its operator and length.
func lenConstraint(d string) (operator string, length int, err error) {
	operator, value, err := splitOpValue(d, 3)
	if err != nil {
		return "", 0, err
	}
	length, err = strconv.Atoi(value)
	if err != nil {
		return "", 0, fmt.Errorf("%w: %s", ErrDirective, err)
	}
	return operator, length, nil
}

// valCheck is a parsed "val" directive.
type valCheck[T any] struct {
	operator string
	v        T
}

// scalar is the parsed directives of a type that has an order and a zero value.
type scalar[T any] struct {
	required   bool
	hasDefault bool
	def        T
	checks     []valCheck[T]
}

// isEmpty indicates that there are no directives to enforce.
func (s *scalar[T]) isEmpty() bool {
	return !s.required && !s.hasDefault && len(s.checks) == 0
}

// compileScalar parses the directives of a scalar other than a string.
func compileScalar[T any](p *plan, refType reflect.Type, tags []string, parseDefault, parseBound func(string) (T, error)) (scalar[T], error) {
	var s scalar[T]
	for _, t := range tags {
		if t == "notzero" {
			s.required = true
		} else if value, ok := strings.CutPrefix(t, "default="); ok {
			def, err := parseDefault(value)
			if err != nil {
				return s, fmt.Errorf("%w: %s", ErrDirective, err)
			}
			err = p.willChange(t)
			if err != nil {
				return s, err
			}
			if !s.hasDefault {
				s.def = def
				s.hasDefault = true
			}
		} else if strings.HasPrefix(t, "val") {
			operator, value, err := splitOpValue(t, 3)
			if err != nil {
				return s, err
			}
			v, err := parseBound(value)
			if err != nil {
				return s, fmt.Errorf("%w: %s", ErrDirective, err)
			}
			s.checks = append(s.checks, valCheck[T]{operator, v})
		} else {
			return s, errInapplicable(t, refType)
		}
	}
	return s, nil
}

// pointedTo strips a type of its pointers. A pointer type that only ever points to itself is returned as is.
func pointedTo(refType reflect.Type) reflect.Type {
	t := refType
	var seen []reflect.Type
	for t.Kind() == reflect.Pointer {
		if slices.Contains(seen, t) {
			return refType
		}
		seen = append(seen, t)
		t = t.Elem()
	}
	return t
}
