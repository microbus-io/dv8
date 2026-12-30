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
	"strings"

	"github.com/microbus-io/errors"
)

// compileStruct compiles the validation of a struct against the incoming tags and the dv8 field tags of each of
// its fields. Directives routed to a field are combined with the field's own.
func (pr planner) compileStruct(p *plan, refType reflect.Type, tags []string) error {
	destination, err := routeOf(refType, tags)
	if err != nil {
		return err
	}
	var routed []string
	for _, t := range tags {
		if strings.HasPrefix(t, "on ") {
			continue
		}
		if strings.HasPrefix(t, "each ") || strings.HasPrefix(t, "key ") || (destination < 0 && t != "notzero") {
			return errInapplicable(t, refType)
		}
		routed = append(routed, t)
	}
	if len(routed) == 0 && len(tags) > 0 {
		return fmt.Errorf("%w: no directives to apply to the field named by '%s'", ErrDirective, tags[0])
	}
	for i := 0; i < refType.NumField(); i++ {
		fld := refType.Field(i)
		fldTags, skipped := fieldDirectives(fld)
		if skipped {
			continue
		}
		if i == destination && len(routed) > 0 {
			if isRouter(fld.Type, fldTags) {
				return fmt.Errorf("%s: %w: '%s' cannot be routed more than one level", fld.Name, ErrDirective, routed[0])
			}
			fldTags = slices.Concat(routed, fldTags)
		}
		fieldPlan, err := pr.plan(fld.Type, fldTags, p.readOnly)
		if err != nil {
			return fmt.Errorf("%s: %w", fld.Name, err)
		}
		if fieldPlan.isEmpty() {
			continue
		}
		index := i
		name := fld.Name
		p.steps = append(p.steps, func(r *run, refVal reflect.Value) error {
			err := fieldPlan.execute(r, refVal.Field(index))
			if err != nil {
				return errors.New("%s: %w", name, err)
			}
			return nil
		})
		p.includes(fieldPlan, func(refVal reflect.Value) bool {
			return fieldPlan.mayChange(refVal.Field(index))
		})
	}
	// Fields may set defaults
	if tagsContain(tags, "notzero") {
		p.steps = append(p.steps, requireNonZero)
	}
	return nil
}

// routeOf returns the index of the field that directives set on a struct are routed to, or -1 if there is none.
// The field is either named by an "on" directive or tagged with "delegate".
func routeOf(refType reflect.Type, tags []string) (int, error) {
	delegate := -1
	for i := 0; i < refType.NumField(); i++ {
		fld := refType.Field(i)
		_, skipped := fieldDirectives(fld)
		if skipped || !isDelegate(fld) {
			continue
		}
		if delegate >= 0 {
			return 0, fmt.Errorf("%w: more than one 'delegate' in %s", ErrDirective, refType)
		}
		delegate = i
	}
	on := -1
	for _, t := range tags {
		name, ok := strings.CutPrefix(t, "on ")
		if !ok {
			continue
		}
		if on >= 0 {
			return 0, fmt.Errorf("%w: more than one 'on'", ErrDirective)
		}
		if delegate >= 0 {
			return 0, fmt.Errorf("%w: 'on' cannot be set on %s because it has a 'delegate'", ErrDirective, refType)
		}
		fld, ok := refType.FieldByName(name)
		if !ok {
			return 0, fmt.Errorf("%w: no field '%s' for 'on'", ErrDirective, name)
		}
		if len(fld.Index) > 1 {
			return 0, fmt.Errorf("%w: field '%s' for 'on' is promoted from an embedded struct", ErrDirective, name)
		}
		if _, skipped := fieldDirectives(fld); skipped {
			return 0, fmt.Errorf("%w: field '%s' for 'on' is skipped by '-'", ErrDirective, name)
		}
		on = fld.Index[0]
	}
	return max(on, delegate), nil
}

// isRouter indicates if the type is a struct, or a pointer to one, that routes the directives set on it to a field.
func isRouter(refType reflect.Type, tags []string) bool {
	refType = pointedTo(refType)
	if refType.Kind() != reflect.Struct || refType == timeType {
		return false
	}
	destination, err := routeOf(refType, tags)
	return destination >= 0 || err != nil
}

// isDelegate indicates if the field is tagged with "delegate".
func isDelegate(fld reflect.StructField) bool {
	return tagsContain(splitDirectives(fld.Tag.Get("dv8")), "delegate")
}

// fieldDirectives returns the directives that a field sets on its type, or skipped if it is tagged with "-".
func fieldDirectives(fld reflect.StructField) (dirs []string, skipped bool) {
	dirs = splitDirectives(fld.Tag.Get("dv8"))
	if tagsContain(dirs, "-") {
		return nil, true
	}
	return slices.DeleteFunc(dirs, func(d string) bool {
		return d == "" || d == "delegate"
	}), false
}

// nestedDirectives returns the directives that have the "each" or "key" prefix, without it.
func nestedDirectives(tags []string, prefix string) ([]string, error) {
	var nested []string
	for _, t := range tags {
		if d, ok := strings.CutPrefix(t, prefix); ok {
			if strings.HasPrefix(d, "on ") {
				return nil, fmt.Errorf("%w: 'on' cannot be prefixed in '%s'", ErrDirective, t)
			}
			nested = append(nested, d)
		}
	}
	return nested, nil
}

// splitDirectives splits a dv8 tag on commas. A comma preceded by a backslash is part of the
// directive's value rather than a separator, and the backslash is removed.
func splitDirectives(tagVal string) []string {
	segments := strings.Split(tagVal, ",")
	directives := []string{segments[0]}
	for _, seg := range segments[1:] {
		last := directives[len(directives)-1]
		if strings.HasSuffix(last, `\`) {
			directives[len(directives)-1] = last[:len(last)-1] + "," + seg
		} else {
			directives = append(directives, seg)
		}
	}
	return directives
}

func tagsContain(tags []string, val string) bool {
	return slices.Contains(tags, val)
}
