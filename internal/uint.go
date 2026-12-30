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
	"reflect"
	"strconv"
)

// compileUint compiles the validation of an unsigned integer against the tags.
func compileUint(p *plan, refType reflect.Type, tags []string) error {
	parse := func(value string) (uint64, error) {
		return strconv.ParseUint(value, 10, refType.Bits())
	}
	parseBound := func(value string) (uint64, error) {
		return strconv.ParseUint(value, 10, 64)
	}
	s, err := compileScalar(p, refType, tags, parse, parseBound)
	if err != nil || s.isEmpty() {
		return err
	}
	p.steps = append(p.steps, func(_ *run, refVal reflect.Value) error {
		u := refVal.Uint()
		if u == 0 && s.hasDefault && s.def != 0 {
			if !refVal.CanSet() {
				return errNotSettable(refVal)
			}
			refVal.SetUint(s.def)
			u = s.def
		}
		if u == 0 && s.required {
			return errInvalid("non-zero value is required")
		}
		for _, c := range s.checks {
			switch {
			case c.operator == "<=" && u > c.v:
				return errInvalid("must be less than or equal to %d", c.v)
			case c.operator == "<" && u >= c.v:
				return errInvalid("must be less than %d", c.v)
			case c.operator == ">=" && u < c.v:
				return errInvalid("must be greater than or equal to %d", c.v)
			case c.operator == ">" && u <= c.v:
				return errInvalid("must be greater than %d", c.v)
			case c.operator == "!=" && u == c.v:
				return errInvalid("must not equal %d", c.v)
			case c.operator == "==" && u != c.v:
				return errInvalid("must equal %d", c.v)
			}
		}
		return nil
	})
	return nil
}
