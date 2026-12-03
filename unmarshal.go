package appconf

import (
	"fmt"
	"reflect"
	"strings"
	"time"
)

var durationType = reflect.TypeOf(time.Duration(0))

// Unmarshal binds resolved configuration values into dst (a pointer to a struct).
// Field matching checks tags in order: `appconf`, `json`, `yaml`, `toml`, then field name.
func (c *Config) Unmarshal(dst any) error {
	return c.UnmarshalKey("", dst)
}

// UnmarshalKey binds resolved configuration values under prefix into dst.
func (c *Config) UnmarshalKey(prefix string, dst any) error {
	rv := reflect.ValueOf(dst)
	if rv.Kind() != reflect.Pointer || rv.IsNil() {
		return fmt.Errorf("appconf: unmarshal target must be a non-nil pointer")
	}
	elem := rv.Elem()
	if elem.Kind() != reflect.Struct {
		return fmt.Errorf("appconf: unmarshal target must point to a struct")
	}
	return c.unmarshalStruct(prefix, elem)
}

func (c *Config) unmarshalStruct(prefix string, st reflect.Value) error {
	rt := st.Type()
	for i := range rt.NumField() {
		sf := rt.Field(i)
		fv := st.Field(i)
		if !fv.CanSet() {
			continue
		}
		name, explicit, skip := fieldKey(sf)
		if skip {
			continue
		}
		inline := sf.Anonymous && !explicit
		fullKey := name
		if prefix != "" && !inline {
			fullKey = prefix + "." + name
		} else if inline {
			fullKey = prefix
		}

		if fv.Kind() == reflect.Struct && fv.Type() != durationType {
			if err := c.unmarshalStruct(fullKey, fv); err != nil {
				return err
			}
			continue
		}

		val, ok := c.Get(fullKey)
		if !ok || val == nil {
			continue
		}
		if err := assignValue(fv, val); err != nil {
			return fmt.Errorf("appconf: field %s (%s): %w", sf.Name, fullKey, err)
		}
	}
	return nil
}

func fieldKey(sf reflect.StructField) (name string, explicit bool, skip bool) {
	for _, tagName := range []string{"appconf", "json", "yaml", "toml"} {
		if raw, ok := sf.Tag.Lookup(tagName); ok {
			tag, _, _ := strings.Cut(raw, ",")
			if tag == "-" {
				return "", false, true
			}
			if tag != "" {
				return tag, true, false
			}
		}
	}
	return strings.ToLower(sf.Name), false, false
}

func assignValue(fv reflect.Value, val any) error {
	if fv.Type() == durationType {
		d, err := toDuration(val)
		if err != nil {
			return err
		}
		fv.SetInt(int64(d))
		return nil
	}

	switch fv.Kind() {
	case reflect.String:
		fv.SetString(scalarString(val))
		return nil
	case reflect.Bool:
		b, err := toBool(val)
		if err != nil {
			return err
		}
		fv.SetBool(b)
		return nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n, err := toInt64(val)
		if err != nil {
			return err
		}
		if fv.OverflowInt(n) {
			return fmt.Errorf("value %d overflows %s", n, fv.Type())
		}
		fv.SetInt(n)
		return nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		u, err := toUint64(val)
		if err != nil {
			return err
		}
		if fv.OverflowUint(u) {
			return fmt.Errorf("value %d overflows %s", u, fv.Type())
		}
		fv.SetUint(u)
		return nil
	case reflect.Float32, reflect.Float64:
		f, err := toFloat64(val)
		if err != nil {
			return err
		}
		if fv.OverflowFloat(f) {
			return fmt.Errorf("value %g overflows %s", f, fv.Type())
		}
		fv.SetFloat(f)
		return nil
	case reflect.Slice:
		return assignSlice(fv, val)
	default:
		return fmt.Errorf("unsupported field kind %s", fv.Kind())
	}
}

func assignSlice(fv reflect.Value, val any) error {
	elemType := fv.Type().Elem()
	var converted any
	var err error
	if elemType == durationType {
		converted, err = toDurations(val)
	} else {
		switch elemType.Kind() {
		case reflect.String:
			converted, err = toStrings(val)
		case reflect.Int:
			converted, err = toInts(val)
		case reflect.Int64:
			converted, err = toInt64s(val)
		case reflect.Float64:
			converted, err = toFloat64s(val)
		case reflect.Bool:
			converted, err = toBools(val)
		default:
			return fmt.Errorf("unsupported slice element %s", elemType)
		}
	}
	if err != nil {
		return err
	}
	fv.Set(reflect.ValueOf(converted).Convert(fv.Type()))
	return nil
}
