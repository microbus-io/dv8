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

// compileTime compiles the validation of a time against the tags.
func compileTime(p *plan, refType reflect.Type, tags []string) error {
	s, err := compileScalar(p, refType, tags, parseTime, parseTime)
	if err != nil || s.isEmpty() {
		return err
	}
	p.steps = append(p.steps, func(_ *run, refVal reflect.Value) error {
		if !refVal.CanInterface() {
			return errNotSettable(refVal)
		}
		i := refVal.Interface().(time.Time)
		if i.IsZero() && s.hasDefault && !s.def.IsZero() {
			if !refVal.CanSet() {
				return errNotSettable(refVal)
			}
			refVal.Set(reflect.ValueOf(s.def))
			i = s.def
		}
		if i.IsZero() && s.required {
			return errInvalid("non-zero value is required")
		}
		for _, c := range s.checks {
			switch {
			case c.operator == "<=" && i.After(c.v):
				return errInvalid("must be earlier than or equal to %v", c.v)
			case c.operator == "<" && !i.Before(c.v):
				return errInvalid("must be earlier than %v", c.v)
			case c.operator == ">=" && i.Before(c.v):
				return errInvalid("must be later than or equal to %v", c.v)
			case c.operator == ">" && !i.After(c.v):
				return errInvalid("must be later than %v", c.v)
			case c.operator == "!=" && i.Equal(c.v):
				return errInvalid("must not equal %v", c.v)
			case c.operator == "==" && !i.Equal(c.v):
				return errInvalid("must equal %v", c.v)
			}
		}
		return nil
	})
	return nil
}

func parseTime(value string) (time.Time, error) {
	if value == "" {
		return time.Time{}, nil
	}
	layout := ""
	if len(value) == 10 &&
		value[4] == '-' && value[7] == '-' {
		layout = "2006-01-02"
	} else if len(value) == 19 &&
		value[4] == '-' && value[7] == '-' &&
		value[10] == 'T' && value[13] == ':' && value[16] == ':' {
		layout = "2006-01-02T15:04:05"
	} else if len(value) == 19 &&
		value[4] == '-' && value[7] == '-' &&
		value[10] == ' ' && value[13] == ':' && value[16] == ':' {
		layout = "2006-01-02 15:04:05"
	} else if len(value) >= 20 &&
		value[4] == '-' && value[7] == '-' &&
		value[10] == 'T' && value[13] == ':' && value[16] == ':' {
		layout = time.RFC3339Nano
		if value[19] != '.' {
			layout = time.RFC3339
		}
	}
	return time.Parse(layout, value)
}

func mustParseTime(value string) time.Time {
	t, err := parseTime(value)
	if err != nil {
		panic(err)
	}
	return t
}
