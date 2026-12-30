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
	"strings"

	"github.com/microbus-io/errors"
)

// compileMap compiles the validation of a map against the tags.
// Unprefixed directives apply to the map itself; "each" directives distribute to its values and "key" directives
// to its keys, which are read-only.
func (pr planner) compileMap(p *plan, refType reflect.Type, tags []string) error {
	for _, t := range tags {
		if strings.HasPrefix(t, "each ") || strings.HasPrefix(t, "key ") {
			continue
		} else if t == "notzero" || t == "notnil" {
			p.steps = append(p.steps, requireNonZero)
		} else if strings.HasPrefix(t, "len") {
			check, err := compileLenCheck(t)
			if err != nil {
				return err
			}
			p.steps = append(p.steps, check)
		} else {
			return errInapplicable(t, refType)
		}
	}
	keyTags, err := nestedDirectives(tags, "key ")
	if err != nil {
		return err
	}
	keyPlan, err := pr.plan(refType.Key(), keyTags, true)
	if err != nil {
		return err
	}
	eachTags, err := nestedDirectives(tags, "each ")
	if err != nil {
		return err
	}
	valPlan, err := pr.plan(refType.Elem(), eachTags, false)
	if err != nil {
		return err
	}
	if keyPlan.isEmpty() && valPlan.isEmpty() {
		return nil
	}
	p.steps = append(p.steps, func(r *run, refVal reflect.Value) error {
		// A map that is nested in another can be written to even though it is not addressable
		canWrite := refVal.CanSet() || (r.inMap && refVal.CanInterface())
		defer func(inMap bool) { r.inMap = inMap }(r.inMap)
		r.inMap = canWrite
		iter := refVal.MapRange()
		for iter.Next() {
			key := iter.Key()
			err := keyPlan.execute(r, key)
			if err != nil {
				return errors.New("[%v] key: %w", key, err)
			}
			if valPlan.isEmpty() {
				continue
			}
			val := iter.Value()
			// Map values are not addressable so a value that may change is copied and written back
			writeBack := canWrite && valPlan.mayChange(val)
			if writeBack {
				if !key.Equal(key) {
					// A key containing NaN doesn't equal itself, so writing to it adds an entry
					return errInvalid("[%v]: the value of a key containing NaN cannot be modified", key)
				}
				val = addressableCopy(val)
			}
			err = valPlan.execute(r, val)
			if err != nil {
				return errors.New("[%v]: %w", key, err)
			}
			if writeBack {
				refVal.SetMapIndex(key, val)
			}
		}
		return nil
	})
	return nil
}

// compileLenCheck compiles a length constraint on a map, array, or slice.
func compileLenCheck(d string) (step, error) {
	operator, l, err := lenConstraint(d)
	if err != nil {
		return nil, err
	}
	return func(_ *run, refVal reflect.Value) error {
		length := refVal.Len()
		switch {
		case operator == "<=" && length > l:
			return errInvalid("length must be less than or equal to %d", l)
		case operator == "<" && length >= l:
			return errInvalid("length must be less than %d", l)
		case operator == ">=" && length < l:
			return errInvalid("length must be greater than or equal to %d", l)
		case operator == ">" && length <= l:
			return errInvalid("length must be greater than %d", l)
		case operator == "!=" && length == l:
			return errInvalid("length must not equal %d", l)
		case operator == "==" && length != l:
			return errInvalid("length must equal %d", l)
		}
		return nil
	}, nil
}
