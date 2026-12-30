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
	"slices"
	"strings"
)

// compilePointer compiles the validation of a pointer against the tags.
// The tags pass through to the pointed-to value, with two exceptions. A default set on a pointer to a scalar
// replaces only nil: a non-nil pointer is an explicit value, even if that value is zero. And notnil passes only to
// a struct that routes it to a field that can be nil.
func (pr planner) compilePointer(p *plan, refType reflect.Type, tags []string) error {
	if pointedTo(refType).Kind() == reflect.Pointer {
		// The pointer only ever points to itself so there is no other type to check the directives
		for _, t := range tags {
			if t != "notzero" && t != "notnil" {
				return errInapplicable(t, refType)
			}
		}
	}
	required := tagsContain(tags, "notzero") || tagsContain(tags, "notnil")
	elemType := refType.Elem()
	if !routesNotNil(elemType, tags) {
		tags = withoutTags(tags, func(t string) bool { return t == "notnil" })
	}
	// The pointed-to value can be changed even if the pointer is read-only
	sub, err := pr.plan(elemType, tags, false)
	if err != nil {
		return err
	}
	var fill *plan // Runs on a newly allocated zero value in place of nil
	if i := slices.IndexFunc(tags, isDefault); i >= 0 && isPointerToScalar(refType) {
		err := p.willChange(tags[i])
		if err != nil {
			return err
		}
		fill = sub
		if elemType.Kind() != reflect.Pointer {
			sub, err = pr.plan(elemType, withoutTags(tags, isDefault), false)
			if err != nil {
				return err
			}
		}
	}
	if !required && fill == nil && sub.isEmpty() {
		return nil
	}
	p.steps = append(p.steps, func(r *run, refVal reflect.Value) error {
		if !refVal.IsNil() {
			return sub.execute(r, refVal.Elem())
		}
		if fill != nil {
			if !refVal.CanSet() {
				return errNotSettable(refVal)
			}
			refVal.Set(reflect.New(elemType))
			return fill.execute(r, refVal.Elem())
		}
		if required {
			return errInvalid("value is required")
		}
		return nil
	})
	return nil
}

// routesNotNil indicates if the type is a struct, or a pointer to one, that routes the directives set on it to a field
// that can be nil.
func routesNotNil(refType reflect.Type, tags []string) bool {
	if !isRouter(refType, tags) {
		return false
	}
	refType = pointedTo(refType)
	destination, err := routeOf(refType, tags)
	if err != nil {
		return false
	}
	switch refType.Field(destination).Type.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Map, reflect.Interface:
		return true
	}
	return false
}

// isPointerToScalar indicates if the type is a pointer, at any depth, to a type that can take a default value.
func isPointerToScalar(refType reflect.Type) bool {
	refType = pointedTo(refType)
	switch refType.Kind() {
	case reflect.String, reflect.Bool, reflect.Float32, reflect.Float64,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return true
	}
	return refType == timeType
}

// isDefault indicates if the tag is a default directive.
func isDefault(tag string) bool {
	return strings.HasPrefix(tag, "default=")
}

// withoutTags returns the tags excluding those that match.
func withoutTags(tags []string, match func(tag string) bool) []string {
	return slices.DeleteFunc(slices.Clone(tags), match)
}
