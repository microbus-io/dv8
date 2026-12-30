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
	"context"
	"reflect"
	"strings"

	"github.com/microbus-io/errors"
)

// compilePointer compiles the validation of a pointer against the tags.
// The tags pass through to the pointed-to value, except that a default set on a pointer to a scalar
// replaces only nil: a non-nil pointer is an explicit value, even if that value is zero.
func compilePointer(refType reflect.Type, tags []string, memo map[planKey]*plan) []step {
	required := tagsContain(tags, "notzero") || tagsContain(tags, "notnil")
	elemType := refType.Elem()
	sub := buildPlan(elemType, tags, memo)
	var fill *plan // Runs on a newly allocated zero value in place of nil
	if hasDefault(tags) && isPointerToScalar(refType) {
		fill = sub
		if elemType.Kind() != reflect.Pointer {
			sub = buildPlan(elemType, withoutDefault(tags), memo)
		}
	}
	if !required && fill == nil && sub.isEmpty() {
		return nil
	}
	return []step{func(ctx context.Context, refVal reflect.Value) error {
		if !refVal.IsNil() {
			return sub.execute(ctx, refVal.Elem())
		}
		if fill != nil {
			if !refVal.CanSet() {
				return errors.New("data must be passed by reference")
			}
			refVal.Set(reflect.New(elemType))
			return fill.execute(ctx, refVal.Elem())
		}
		if required {
			return errInvalid("value is required")
		}
		return nil
	}}
}

// isPointerToScalar indicates if the type is a pointer, at any depth, to a type that can take a default value.
func isPointerToScalar(refType reflect.Type) bool {
	for refType.Kind() == reflect.Pointer {
		refType = refType.Elem()
	}
	switch typeCategory(refType) {
	case "string", "int", "uint", "float", "bool", "duration", "time":
		return true
	}
	return false
}

// hasDefault indicates if the tags include a default directive.
func hasDefault(tags []string) bool {
	for _, t := range tags {
		if strings.HasPrefix(t, "default=") {
			return true
		}
	}
	return false
}

// withoutDefault returns the tags excluding any default directives.
func withoutDefault(tags []string) []string {
	var filtered []string
	for _, t := range tags {
		if !strings.HasPrefix(t, "default=") {
			filtered = append(filtered, t)
		}
	}
	return filtered
}
