package appconf

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"strconv"
	"strings"
	"time"
)

func lookupOrZero[T any](key string, fn func(string) (T, bool, error)) T {
	v, _, err := fn(key)
	if err != nil {
		slog.Debug("config lookup failed", "key", key, "err", err)
		var zero T
		return zero
	}
	return v
}

// GetString returns the value for key as a string, or "" if unset.
func (c *Config) GetString(key string) string {
	return lookupOrZero(key, c.LookupString)
}

// LookupString returns the value for key as a string, whether it was set, and any conversion error.
func (c *Config) LookupString(key string) (string, bool, error) {
	v, ok := c.Get(key)
	if !ok || v == nil {
		return "", false, nil
	}
	return scalarString(v), true, nil
}

// GetBool returns the value for key as a bool, or false if unset/invalid.
func (c *Config) GetBool(key string) bool {
	return lookupOrZero(key, c.LookupBool)
}

// LookupBool returns the value for key as a bool, whether it was set, and any conversion error.
func (c *Config) LookupBool(key string) (bool, bool, error) {
	v, ok := c.Get(key)
	if !ok || v == nil {
		return false, false, nil
	}
	b, err := toBool(v)
	return b, true, err
}

// GetInt returns the value for key as an int, or 0 if unset/invalid.
func (c *Config) GetInt(key string) int {
	return lookupOrZero(key, c.LookupInt)
}

// LookupInt returns the value for key as an int, whether it was set, and any conversion error.
func (c *Config) LookupInt(key string) (int, bool, error) {
	v, ok := c.Get(key)
	if !ok || v == nil {
		return 0, false, nil
	}
	n, err := toInt(v)
	return n, true, err
}

// GetInt64 returns the value for key as an int64, or 0 if unset/invalid.
func (c *Config) GetInt64(key string) int64 {
	return lookupOrZero(key, c.LookupInt64)
}

// LookupInt64 returns the value for key as an int64, whether it was set, and any conversion error.
func (c *Config) LookupInt64(key string) (int64, bool, error) {
	v, ok := c.Get(key)
	if !ok || v == nil {
		return 0, false, nil
	}
	n, err := toInt64(v)
	return n, true, err
}

// GetFloat64 returns the value for key as a float64, or 0 if unset/invalid.
func (c *Config) GetFloat64(key string) float64 {
	return lookupOrZero(key, c.LookupFloat64)
}

// LookupFloat64 returns the value for key as a float64, whether it was set, and any conversion error.
func (c *Config) LookupFloat64(key string) (float64, bool, error) {
	v, ok := c.Get(key)
	if !ok || v == nil {
		return 0, false, nil
	}
	f, err := toFloat64(v)
	return f, true, err
}

// GetDuration returns the value for key as a time.Duration, or 0 if unset/invalid.
func (c *Config) GetDuration(key string) time.Duration {
	return lookupOrZero(key, c.LookupDuration)
}

// LookupDuration returns the value for key as a time.Duration, whether it was set, and any conversion error.
func (c *Config) LookupDuration(key string) (time.Duration, bool, error) {
	v, ok := c.Get(key)
	if !ok || v == nil {
		return 0, false, nil
	}
	d, err := toDuration(v)
	return d, true, err
}

// GetStrings returns the value for key as a []string. Comma-separated strings
// (common in environment variables) are split cleanly.
func (c *Config) GetStrings(key string) []string {
	return lookupOrZero(key, c.LookupStrings)
}

// LookupStrings returns the value for key as a []string, whether it was set, and any conversion error.
func (c *Config) LookupStrings(key string) ([]string, bool, error) {
	v, ok := c.Get(key)
	if !ok || v == nil {
		return nil, false, nil
	}
	s, err := toStrings(v)
	return s, true, err
}

// GetInts returns the value for key as a []int.
func (c *Config) GetInts(key string) []int {
	return lookupOrZero(key, c.LookupInts)
}

// LookupInts returns the value for key as a []int, whether it was set, and any conversion error.
func (c *Config) LookupInts(key string) ([]int, bool, error) {
	v, ok := c.Get(key)
	if !ok || v == nil {
		return nil, false, nil
	}
	ints, err := toInts(v)
	return ints, true, err
}

// GetDurations returns the value for key as a []time.Duration.
func (c *Config) GetDurations(key string) []time.Duration {
	return lookupOrZero(key, c.LookupDurations)
}

// LookupDurations returns the value for key as a []time.Duration, whether it was set, and any conversion error.
func (c *Config) LookupDurations(key string) ([]time.Duration, bool, error) {
	v, ok := c.Get(key)
	if !ok || v == nil {
		return nil, false, nil
	}
	ds, err := toDurations(v)
	return ds, true, err
}

func scalarString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case json.Number:
		return x.String()
	case fmt.Stringer:
		return x.String()
	default:
		return fmt.Sprint(x)
	}
}

func toBool(v any) (bool, error) {
	switch x := v.(type) {
	case bool:
		return x, nil
	case string:
		b, err := strconv.ParseBool(strings.TrimSpace(x))
		if err != nil {
			return false, err
		}
		return b, nil
	case int:
		return x != 0, nil
	case int64:
		return x != 0, nil
	case float64:
		return x != 0, nil
	case json.Number:
		n, err := x.Int64()
		if err != nil {
			return false, err
		}
		return n != 0, nil
	default:
		return false, fmt.Errorf("cannot convert %T to bool", v)
	}
}

func toInt(v any) (int, error) {
	n, err := toInt64(v)
	return int(n), err
}

func toInt64(v any) (int64, error) {
	switch x := v.(type) {
	case int:
		return int64(x), nil
	case int64:
		return x, nil
	case int32:
		return int64(x), nil
	case int16:
		return int64(x), nil
	case int8:
		return int64(x), nil
	case uint:
		if uint64(x) > math.MaxInt64 {
			return 0, fmt.Errorf("uint value %d overflows int64", x)
		}
		return int64(x), nil
	case uint64:
		if x > math.MaxInt64 {
			return 0, fmt.Errorf("uint64 value %d overflows int64", x)
		}
		return int64(x), nil
	case uint32:
		return int64(x), nil
	case uint16:
		return int64(x), nil
	case uint8:
		return int64(x), nil
	case float64:
		return int64(x), nil
	case float32:
		return int64(x), nil
	case json.Number:
		if n, err := x.Int64(); err == nil {
			return n, nil
		}
		f, err := x.Float64()
		return int64(f), err
	case string:
		return strconv.ParseInt(strings.TrimSpace(x), 0, 64)
	default:
		return 0, fmt.Errorf("cannot convert %T to int64", v)
	}
}

func toUint64(v any) (uint64, error) {
	switch x := v.(type) {
	case uint:
		return uint64(x), nil
	case uint64:
		return x, nil
	case uint32:
		return uint64(x), nil
	case uint16:
		return uint64(x), nil
	case uint8:
		return uint64(x), nil
	case int:
		if x < 0 {
			return 0, fmt.Errorf("negative value %d cannot convert to uint64", x)
		}
		return uint64(x), nil
	case int64:
		if x < 0 {
			return 0, fmt.Errorf("negative value %d cannot convert to uint64", x)
		}
		return uint64(x), nil
	case float64:
		if x < 0 {
			return 0, fmt.Errorf("negative value %g cannot convert to uint64", x)
		}
		return uint64(x), nil
	case json.Number:
		if n, err := x.Int64(); err == nil {
			if n < 0 {
				return 0, fmt.Errorf("negative value %d cannot convert to uint64", n)
			}
			return uint64(n), nil
		}
		return strconv.ParseUint(x.String(), 0, 64)
	case string:
		return strconv.ParseUint(strings.TrimSpace(x), 0, 64)
	default:
		return 0, fmt.Errorf("cannot convert %T to uint64", v)
	}
}

func toFloat64(v any) (float64, error) {
	switch x := v.(type) {
	case float64:
		return x, nil
	case float32:
		return float64(x), nil
	case int:
		return float64(x), nil
	case int64:
		return float64(x), nil
	case json.Number:
		return x.Float64()
	case string:
		return strconv.ParseFloat(strings.TrimSpace(x), 64)
	default:
		return 0, fmt.Errorf("cannot convert %T to float64", v)
	}
}

func toDuration(v any) (time.Duration, error) {
	switch x := v.(type) {
	case time.Duration:
		return x, nil
	case string:
		return time.ParseDuration(strings.TrimSpace(x))
	case int:
		return time.Duration(x), nil
	case int64:
		return time.Duration(x), nil
	case float64:
		return time.Duration(x), nil
	case json.Number:
		n, err := x.Int64()
		return time.Duration(n), err
	default:
		return 0, fmt.Errorf("cannot convert %T to duration", v)
	}
}

func toStrings(v any) ([]string, error) {
	switch x := v.(type) {
	case []string:
		return append([]string(nil), x...), nil
	case []any:
		out := make([]string, 0, len(x))
		for _, item := range x {
			out = append(out, scalarString(item))
		}
		return out, nil
	case string:
		return splitCSV(x), nil
	default:
		return nil, fmt.Errorf("cannot convert %T to []string", v)
	}
}

func toInts(v any) ([]int, error) {
	if s, ok := v.([]int64); ok {
		return mapSlice(s, func(n int64) (int, error) { return int(n), nil })
	}
	return toTypedSlice(v, "int", toInt)
}

func toInt64s(v any) ([]int64, error) {
	return toTypedSlice(v, "int64", toInt64)
}

func toFloat64s(v any) ([]float64, error) {
	return toTypedSlice(v, "float64", toFloat64)
}

func toBools(v any) ([]bool, error) {
	return toTypedSlice(v, "bool", toBool)
}

func toDurations(v any) ([]time.Duration, error) {
	return toTypedSlice(v, "time.Duration", toDuration)
}

func toTypedSlice[T any](v any, typeName string, conv func(any) (T, error)) ([]T, error) {
	switch x := v.(type) {
	case []T:
		return append([]T(nil), x...), nil
	case []string:
		return mapSlice(x, func(s string) (T, error) { return conv(s) })
	case []any:
		return mapSlice(x, conv)
	case string:
		return mapSlice(splitCSV(x), func(s string) (T, error) { return conv(s) })
	default:
		return nil, fmt.Errorf("cannot convert %T to []%s", v, typeName)
	}
}

func mapSlice[In, Out any](in []In, fn func(In) (Out, error)) ([]Out, error) {
	out := make([]Out, 0, len(in))
	for _, item := range in {
		v, err := fn(item)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

func splitCSV(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	raw := strings.Split(s, ",")
	out := make([]string, 0, len(raw))
	for _, p := range raw {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}
