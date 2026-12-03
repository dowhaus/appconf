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
		name, skip := fieldKey(sf)
		if skip {
			continue
		}
		fullKey := name
		if prefix != "" && !sf.Anonymous {
			fullKey = prefix + "." + name
		} else if sf.Anonymous && prefix != "" {
			fullKey = prefix
		}

		if fv.Kind() == reflect.Struct && fv.Type() != durationType {
			nextPrefix := fullKey
			if sf.Anonymous {
				nextPrefix = prefix
			}
			if err := c.unmarshalStruct(nextPrefix, fv); err != nil {
				return err
			}
			continue
		}

		val, ok := c.Get(fullKey)
		if !ok {
			continue
		}
		if err := assignValue(fv, val); err != nil {
			return fmt.Errorf("appconf: field %s (%s): %w", sf.Name, fullKey, err)
		}
	}
	return nil
}

func fieldKey(sf reflect.StructField) (string, bool) {
	for _, tagName := range []string{"appconf", "json", "yaml", "toml"} {
		if raw, ok := sf.Tag.Lookup(tagName); ok {
			name, _, _ := strings.Cut(raw, ",")
			if name == "-" {
				return "", true
			}
			if name != "" {
				return name, false
			}
		}
	}
	return strings.ToLower(sf.Name), false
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
		fv.SetInt(n)
		return nil
	case reflect.Float32, reflect.Float64:
		f, err := toFloat64(val)
		if err != nil {
			return err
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
	if elemType == durationType {
		ds, err := toDurations(val)
		if err != nil {
			return err
		}
		fv.Set(reflect.ValueOf(ds))
		return nil
	}
	switch elemType.Kind() {
	case reflect.String:
		ss, err := toStrings(val)
		if err != nil {
			return err
		}
		fv.Set(reflect.ValueOf(ss))
		return nil
	case reflect.Int:
		is, err := toInts(val)
		if err != nil {
			return err
		}
		fv.Set(reflect.ValueOf(is))
		return nil
	default:
		return fmt.Errorf("unsupported slice element %s", elemType)
	}
}
