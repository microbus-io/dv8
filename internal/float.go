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
	"errors"
	"math"
	"reflect"
	"strconv"
)

// compileFloat compiles the validation of a floating point number against the tags.
func compileFloat(p *plan, refType reflect.Type, tags []string) error {
	parse := func(value string) (float64, error) {
		return strconv.ParseFloat(value, refType.Bits())
	}
	parseBound := func(value string) (float64, error) {
		v, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return 0, err
		}
		if math.IsNaN(v) {
			return 0, errors.New("cannot compare to NaN")
		}
		rounded, err := strconv.ParseFloat(value, refType.Bits())
		if err != nil {
			return v, nil // Out of range of a float32
		}
		// Compare in the precision of the field because float32(0.1) != float64(0.1)
		return rounded, nil
	}
	s, err := compileScalar(p, refType, tags, parse, parseBound)
	if err != nil || s.isEmpty() {
		return err
	}
	p.steps = append(p.steps, func(_ *run, refVal reflect.Value) error {
		f := refVal.Float()
		if f == 0 && s.hasDefault && s.def != 0 {
			if !refVal.CanSet() {
				return errNotSettable(refVal)
			}
			refVal.SetFloat(s.def)
			f = s.def
		}
		if f == 0 && s.required {
			return errInvalid("non-zero value is required")
		}
		// Orderings are negated rather than inverted so that NaN fails them
		for _, c := range s.checks {
			switch {
			case c.operator == "<=" && !(f <= c.v):
				return errInvalid("must be less than or equal to %f", c.v)
			case c.operator == "<" && !(f < c.v):
				return errInvalid("must be less than %f", c.v)
			case c.operator == ">=" && !(f >= c.v):
				return errInvalid("must be greater than or equal to %f", c.v)
			case c.operator == ">" && !(f > c.v):
				return errInvalid("must be greater than %f", c.v)
			case c.operator == "!=" && f == c.v:
				return errInvalid("must not equal %f", c.v)
			case c.operator == "==" && f != c.v:
				return errInvalid("must equal %f", c.v)
			}
		}
		return nil
	})
	return nil
}
