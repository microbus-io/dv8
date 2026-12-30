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
	"strconv"
)

// compileBool compiles the validation of a boolean against the tags.
func compileBool(p *plan, refType reflect.Type, tags []string) error {
	s, err := compileScalar(p, refType, tags, strconv.ParseBool, strconv.ParseBool)
	if err != nil || s.isEmpty() {
		return err
	}
	for _, c := range s.checks {
		if c.operator != "==" && c.operator != "!=" {
			return fmt.Errorf("%w: unsupported operator '%s'", ErrDirective, c.operator)
		}
	}
	p.steps = append(p.steps, func(_ *run, refVal reflect.Value) error {
		b := refVal.Bool()
		if !b && s.hasDefault && s.def {
			if !refVal.CanSet() {
				return errNotSettable(refVal)
			}
			refVal.SetBool(s.def)
			b = s.def
		}
		if !b && s.required {
			return errInvalid("non-zero value is required")
		}
		for _, c := range s.checks {
			switch {
			case c.operator == "!=" && b == c.v:
				return errInvalid("must not equal %v", c.v)
			case c.operator == "==" && b != c.v:
				return errInvalid("must equal %v", c.v)
			}
		}
		return nil
	})
	return nil
}
