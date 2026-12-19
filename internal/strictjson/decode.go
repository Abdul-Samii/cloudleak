// Package strictjson rejects ambiguous input before decoding typed records.
package strictjson

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
)

func Decode(data []byte, dst any) error {
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	if !valid(d, reflect.TypeOf(dst).Elem()) || json.Unmarshal(data, dst) != nil {
		return errors.New("invalid JSON, duplicate key or unexpected field")
	}
	return nil
}

// The standard decoder alone accepts duplicate keys, case variants and null.
func valid(d *json.Decoder, t reflect.Type) bool {
	v, err := d.Token()
	if err != nil || v == nil {
		return false
	}
	switch v {
	case json.Delim('{'):
		if t.Kind() != reflect.Struct && t.Kind() != reflect.Map {
			return false
		}
		seen := map[string]bool{}
		for d.More() {
			k, err := d.Token()
			key, ok := k.(string)
			if err != nil || !ok || seen[key] {
				return false
			}
			seen[key] = true
			var field reflect.Type
			if t.Kind() == reflect.Map {
				field = t.Elem()
			} else {
				for f := range t.Fields() {
					if key != "-" && strings.Split(f.Tag.Get("json"), ",")[0] == key {
						field = f.Type
						break
					}
				}
			}
			if field == nil || !valid(d, field) {
				return false
			}
		}
	case json.Delim('['):
		if t.Kind() != reflect.Slice {
			return false
		}
		for d.More() {
			if !valid(d, t.Elem()) {
				return false
			}
		}
	default:
		return true
	}
	_, err = d.Token()
	return err == nil
}
