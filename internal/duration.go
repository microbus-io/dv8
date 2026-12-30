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
	"time"
)

// compileDuration compiles the validation of a duration against the tags.
func compileDuration(p *plan, refType reflect.Type, tags []string) error {
	s, err := compileScalar(p, refType, tags, time.ParseDuration, time.ParseDuration)
	if err != nil || s.isEmpty() {
		return err
	}
	p.steps = append(p.steps, func(_ *run, refVal reflect.Value) error {
		d := time.Duration(refVal.Int())
		if d == 0 && s.hasDefault && s.def != 0 {
			if !refVal.CanSet() {
				return errNotSettable(refVal)
			}
			refVal.SetInt(int64(s.def))
			d = s.def
		}
		if d == 0 && s.required {
			return errInvalid("non-zero value is required")
		}
		for _, c := range s.checks {
			switch {
			case c.operator == "<=" && d > c.v:
				return errInvalid("must be less than or equal to %v", c.v)
			case c.operator == "<" && d >= c.v:
				return errInvalid("must be less than %v", c.v)
			case c.operator == ">=" && d < c.v:
				return errInvalid("must be greater than or equal to %v", c.v)
			case c.operator == ">" && d <= c.v:
				return errInvalid("must be greater than %v", c.v)
			case c.operator == "!=" && d == c.v:
				return errInvalid("must not equal %v", c.v)
			case c.operator == "==" && d != c.v:
				return errInvalid("must equal %v", c.v)
			}
		}
		return nil
	})
	return nil
}
