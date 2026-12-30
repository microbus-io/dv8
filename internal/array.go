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

// compileArray compiles the validation of an array or slice against the tags.
// Unprefixed directives apply to the array itself; "each" directives distribute to its elements.
func (pr planner) compileArray(p *plan, refType reflect.Type, tags []string) error {
	isSlice := refType.Kind() == reflect.Slice
	for _, t := range tags {
		if strings.HasPrefix(t, "each ") {
			continue
		} else if isSlice && (t == "notzero" || t == "notnil") {
			p.steps = append(p.steps, requireNonZero)
		} else if strings.HasPrefix(t, "len") {
			check, err := compileLenCheck(t)
			if err != nil {
				return err
			}
			p.steps = append(p.steps, check)
		} else if t != "notzero" {
			return errInapplicable(t, refType)
		}
	}
	eachTags, err := nestedDirectives(tags, "each ")
	if err != nil {
		return err
	}
	elemPlan, err := pr.plan(refType.Elem(), eachTags, p.readOnly)
	if err != nil {
		return err
	}
	if !elemPlan.isEmpty() {
		p.steps = append(p.steps, func(r *run, refVal reflect.Value) error {
			for j := 0; j < refVal.Len(); j++ {
				err := elemPlan.execute(r, refVal.Index(j))
				if err != nil {
					return errors.New("[%d]: %w", j, err)
				}
			}
			return nil
		})
	}
	if !isSlice {
		// Unlike those of a slice, the elements of an array are part of its value
		p.includes(elemPlan, func(refVal reflect.Value) bool {
			for j := 0; j < refVal.Len(); j++ {
				if elemPlan.mayChange(refVal.Index(j)) {
					return true
				}
			}
			return false
		})
		// Elements may set defaults
		if tagsContain(tags, "notzero") {
			p.steps = append(p.steps, requireNonZero)
		}
	}
	return nil
}
