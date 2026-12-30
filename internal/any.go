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
	"net/http"
	"reflect"
	"runtime"
	"sync"

	"github.com/microbus-io/errors"
)

// compileOther compiles the validation of interfaces, and of types that support no directive other than notzero.
// The dynamic type of an interface is unknown at compile time, so no other directive is applicable to it.
func compileOther(p *plan, refType reflect.Type, tags []string) error {
	for _, t := range tags {
		if t != "notzero" && !(t == "notnil" && refType.Kind() == reflect.Interface) {
			return errInapplicable(t, refType)
		}
	}
	if len(tags) > 0 {
		p.steps = append(p.steps, requireNonZero)
	}
	return nil
}

// requireNonZero is a step that fails on the zero value of the type.
func requireNonZero(_ *run, refVal reflect.Value) error {
	if refVal.IsZero() {
		return errInvalid("value is required")
	}
	return nil
}

var (
	validatorType          = reflect.TypeFor[Validator]()
	validatorNoContextType = reflect.TypeFor[validatorNoContext]()
)

// isValidator indicates if the type implements either variant of the Validate method.
func isValidator(refType reflect.Type) bool {
	return refType.Implements(validatorType) || refType.Implements(validatorNoContextType)
}

// compileValidatorCall adds the call to the type's Validate method to the plan, if implemented.
// If the fields of the type are validated too, a promoted method is left for the embedded field to call.
func compileValidatorCall(p *plan, refType reflect.Type, validatesFields bool) {
	switch refType.Kind() {
	case reflect.Pointer:
		// The plan of the pointed-to type makes the call
		return
	case reflect.Interface:
		p.steps = append(p.steps, validateInterface)
		p.changes = append(p.changes, func(refVal reflect.Value) bool {
			held := refVal.Elem()
			return held.IsValid() && held.Kind() != reflect.Pointer && validatorCallOf(held.Type()).mayChange(held)
		})
		return
	}
	if !isValidator(reflect.PointerTo(refType)) {
		return
	}
	embedded := promotedFrom(refType)
	if embedded != nil && validatesFields && callsValidator(refType, embedded) {
		return
	}
	if !isValidator(refType) {
		// A method with a pointer receiver may change the value
		p.changes = append(p.changes, func(reflect.Value) bool { return true })
	}
	p.steps = append(p.steps, func(r *run, refVal reflect.Value) error {
		if !refVal.CanInterface() {
			return nil // Go doesn't allow calling methods of unexported fields
		}
		if embedded != nil {
			fld, err := refVal.FieldByIndexErr(embedded)
			if err != nil {
				return nil
			}
			for fld.Kind() == reflect.Pointer || fld.Kind() == reflect.Interface {
				if fld.IsNil() {
					return nil
				}
				fld = fld.Elem()
			}
		}
		if !refVal.CanAddr() {
			refVal = addressableCopy(refVal)
		}
		return callValidator(r, refVal.Addr().Interface())
	})
}

// validateInterface is a step that calls the Validate method of the value held by an interface, if implemented.
func validateInterface(r *run, refVal reflect.Value) error {
	if refVal.IsNil() || !refVal.CanInterface() {
		return nil
	}
	held := refVal.Elem()
	if held.Kind() == reflect.Pointer {
		if held.IsNil() {
			return nil
		}
		return validatorCallOf(held.Type().Elem()).execute(r, held.Elem())
	}
	call := validatorCallOf(held.Type())
	if !call.mayChange(held) || !refVal.CanSet() {
		return call.execute(r, held)
	}
	held = addressableCopy(held)
	err := call.execute(r, held)
	if err == nil {
		refVal.Set(held)
	}
	return err
}

var cachedValidatorCalls sync.Map // reflect.Type -> *plan

// validatorCallOf returns a plan that only calls the Validate method of a type held by an interface, cached per type.
func validatorCallOf(refType reflect.Type) *plan {
	if cached, ok := cachedValidatorCalls.Load(refType); ok {
		return cached.(*plan)
	}
	p := &plan{}
	compileValidatorCall(p, refType, false)
	cachedValidatorCalls.Store(refType, p)
	return p
}

// callValidator calls the Validate method of the validator.
func callValidator(r *run, validator any) error {
	var err error
	switch v := validator.(type) {
	case Validator:
		err = v.Validate(r.ctx)
	case validatorNoContext:
		err = v.Validate()
	}
	return attributeValidatorError(err)
}

// addressableCopy returns a copy of the value whose pointer methods can be called.
func addressableCopy(refVal reflect.Value) reflect.Value {
	dup := reflect.New(refVal.Type()).Elem()
	dup.Set(refVal)
	return dup
}

// promotedFrom returns the index path of the embedded field that the struct's Validate method is promoted from,
// or nil if the type declares the method itself.
func promotedFrom(refType reflect.Type) []int {
	if refType.Kind() != reflect.Struct || declaresValidate(refType) {
		return nil
	}
	type embedded struct {
		refType reflect.Type
		path    []int
	}
	// Go promotes the method from the shallowest depth
	level := []embedded{{refType: refType}}
	seen := map[reflect.Type]bool{refType: true}
	for len(level) > 0 {
		var next []embedded
		for _, e := range level {
			for i := range e.refType.NumField() {
				fld := e.refType.Field(i)
				if !fld.Anonymous {
					continue
				}
				path := append(append([]int{}, e.path...), i)
				t := fld.Type
				if t.Kind() == reflect.Pointer {
					t = t.Elem()
				}
				if declaresValidate(t) {
					return path
				}
				if t.Kind() == reflect.Struct && !seen[t] {
					seen[t] = true
					next = append(next, embedded{t, path})
				}
			}
		}
		level = next
	}
	return nil
}

// callsValidator indicates if the Validate method that is promoted from the embedded field at the index path is called
// by the plan of any of the fields on the path.
func callsValidator(refType reflect.Type, path []int) bool {
	if refType.Kind() == reflect.Pointer {
		refType = refType.Elem()
	}
	fld := refType.Field(path[0])
	if _, skipped := fieldDirectives(fld); skipped {
		return false
	}
	// Go allows calling methods of the exported fields of an unexported embedded struct
	return fld.IsExported() || (len(path) > 1 && callsValidator(fld.Type, path[1:]))
}

// declaresValidate indicates if the type itself declares a Validate method, rather than promotes that of a field.
func declaresValidate(refType reflect.Type) bool {
	if refType.Kind() == reflect.Interface {
		return isValidator(refType)
	}
	if !isValidator(reflect.PointerTo(refType)) {
		return false
	}
	for _, t := range []reflect.Type{refType, reflect.PointerTo(refType)} {
		method, ok := t.MethodByName("Validate")
		if !ok {
			continue
		}
		fn := runtime.FuncForPC(method.Func.Pointer())
		if fn == nil {
			return true
		}
		// The compiler generates the wrappers of promoted methods
		file, _ := fn.FileLine(fn.Entry())
		if file != "<autogenerated>" {
			return true
		}
	}
	return false
}

// attributeValidatorError attributes a custom validator's failure to the input data, unless the validator chose
// a status code of its own or the failure is a bug in the program.
func attributeValidatorError(err error) error {
	var bug programError
	if err == nil || errors.StatusCode(err) != http.StatusInternalServerError || errors.As(err, &bug) {
		return err
	}
	return errors.Trace(err, http.StatusBadRequest)
}
