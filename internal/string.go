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
	"regexp"
	"slices"
	"strings"
	"sync"
)

var (
	regexpCache   = map[string]*regexp.Regexp{}
	regexpCacheMu sync.RWMutex
)

// compileRegexp compiles a regular expression, caching it for reuse across validations.
func compileRegexp(pattern string) (*regexp.Regexp, error) {
	regexpCacheMu.RLock()
	re, ok := regexpCache[pattern]
	regexpCacheMu.RUnlock()
	if ok {
		return re, nil
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, err
	}
	regexpCacheMu.Lock()
	regexpCache[pattern] = re
	regexpCacheMu.Unlock()
	return re, nil
}

// compileString compiles the validation of a string against the tags.
func compileString(p *plan, refType reflect.Type, tags []string) error {
	// Mutations run first: trim, then the first default, then case folding in tag order
	var trims, defaults, folds []func(s string) string
	required := false
	// Constraint checks run after mutations, in tag order
	var checks []func(s string) error
	for _, t := range tags {
		var mutation *[]func(s string) string
		var mutate func(s string) string
		if t == "notzero" {
			required = true
		} else if t == "trim" {
			mutation, mutate = &trims, strings.TrimSpace
		} else if t == "toupper" {
			mutation, mutate = &folds, strings.ToUpper
		} else if t == "tolower" {
			mutation, mutate = &folds, strings.ToLower
		} else if def, ok := strings.CutPrefix(t, "default="); ok {
			mutation, mutate = &defaults, func(s string) string {
				if s == "" {
					return def
				}
				return s
			}
		} else if strings.HasPrefix(t, "len") {
			operator, l, err := lenConstraint(t)
			if err != nil {
				return err
			}
			checks = append(checks, func(s string) error {
				strLen := len([]rune(s))
				switch {
				case operator == "<=" && strLen > l:
					return errInvalid("length must be less than or equal to %d", l)
				case operator == "<" && strLen >= l:
					return errInvalid("length must be less than %d", l)
				case operator == ">=" && strLen < l:
					return errInvalid("length must be greater than or equal to %d", l)
				case operator == ">" && strLen <= l:
					return errInvalid("length must be greater than %d", l)
				case operator == "!=" && strLen == l:
					return errInvalid("length must not equal %d", l)
				case operator == "==" && strLen != l:
					return errInvalid("length must equal %d", l)
				}
				return nil
			})
		} else if strings.HasPrefix(t, "val") {
			operator, v, err := splitOpValue(t, 3)
			if err != nil {
				return err
			}
			checks = append(checks, func(s string) error {
				switch {
				case operator == "<=" && s > v:
					return errInvalid("must be less than or equal to '%s'", v)
				case operator == "<" && s >= v:
					return errInvalid("must be less than '%s'", v)
				case operator == ">=" && s < v:
					return errInvalid("must be greater than or equal to '%s'", v)
				case operator == ">" && s <= v:
					return errInvalid("must be greater than '%s'", v)
				case operator == "!=" && s == v:
					return errInvalid("must not equal '%s'", v)
				case operator == "==" && s != v:
					return errInvalid("must equal '%s'", v)
				}
				return nil
			})
		} else if pattern, ok := strings.CutPrefix(t, "regexp "); ok && pattern != "" {
			re, err := compileRegexp(pattern)
			if err != nil {
				return fmt.Errorf("%w: %s", ErrDirective, err)
			}
			checks = append(checks, func(s string) error {
				if !re.MatchString(s) {
					return errInvalid("value doesn't match required pattern")
				}
				return nil
			})
		} else if set, ok := strings.CutPrefix(t, "oneof "); ok && set != "" {
			validVals := strings.Split(set, "|")
			checks = append(checks, func(s string) error {
				if !slices.Contains(validVals, s) {
					return errInvalid("value must be one of %s", set)
				}
				return nil
			})
		} else if t == "regexp " || t == "oneof " {
			return fmt.Errorf("%w: incomplete directive '%s'", ErrDirective, t)
		} else {
			return errInapplicable(t, refType)
		}
		if mutation != nil {
			err := p.willChange(t)
			if err != nil {
				return err
			}
			*mutation = append(*mutation, mutate)
		}
	}
	mutations := slices.Concat(trims, defaults[:min(len(defaults), 1)], folds)
	if len(mutations) == 0 && !required && len(checks) == 0 {
		return nil
	}
	p.steps = append(p.steps, func(_ *run, refVal reflect.Value) error {
		s := refVal.String()
		original := s
		for _, m := range mutations {
			s = m(s)
		}
		if s != original {
			if !refVal.CanSet() {
				return errNotSettable(refVal)
			}
			refVal.SetString(s)
		}
		if s == "" && required {
			return errInvalid("value is required")
		}
		for _, check := range checks {
			err := check(s)
			if err != nil {
				return err
			}
		}
		return nil
	})
	return nil
}
