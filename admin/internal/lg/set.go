package lg

import (
	"fmt"
	"math"
	"reflect"
	"strconv"
	"time"

	"go.laravel.com/date"
)

// Set writes value into the field of model (a pointer to a struct) that maps
// to column, converting it to the field's type. A nil value sets a pointer
// field to nil and a plain field to its zero value.
func Set(model any, column string, value any) error {
	v := reflect.ValueOf(model)
	if v.Kind() != reflect.Pointer || v.Elem().Kind() != reflect.Struct {
		return fmt.Errorf("lg.Set: %T is not a pointer to a struct", model)
	}
	v = v.Elem()

	path, ok := fieldIndex(v.Type())[column]
	if !ok {
		return fmt.Errorf("model %s has no field for column %q", v.Type().Name(), column)
	}
	return assign(v.FieldByIndex(path), value)
}

func assign(dst reflect.Value, value any) error {
	if value == nil {
		dst.SetZero()
		return nil
	}

	if dst.Kind() == reflect.Pointer {
		p := reflect.New(dst.Type().Elem())
		if err := assign(p.Elem(), value); err != nil {
			return err
		}
		dst.Set(p)
		return nil
	}

	src := reflect.ValueOf(value)
	// A form gives a day as midnight UTC; the framework's own type for one
	// has no time and no zone.
	if t, ok := value.(time.Time); ok && dst.Type() == reflect.TypeFor[date.Date]() {
		src = reflect.ValueOf(date.Of(t))
	}
	if src.Type().AssignableTo(dst.Type()) {
		dst.Set(src)
		return nil
	}

	switch dst.Kind() {
	case reflect.String:
		dst.SetString(fmt.Sprint(value))
		return nil
	case reflect.Bool:
		b, ok := value.(bool)
		if !ok {
			return fmt.Errorf("cannot store %T in a bool", value)
		}
		dst.SetBool(b)
		return nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n, err := toInt(value)
		if err != nil {
			return err
		}
		if dst.OverflowInt(n) {
			return fmt.Errorf("%d does not fit in %s", n, dst.Type())
		}
		dst.SetInt(n)
		return nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		n, err := toInt(value)
		if err != nil || n < 0 || dst.OverflowUint(uint64(n)) {
			return fmt.Errorf("%v does not fit in %s", value, dst.Type())
		}
		dst.SetUint(uint64(n))
		return nil
	case reflect.Float32, reflect.Float64:
		f, err := toFloat(value)
		if err != nil {
			return err
		}
		dst.SetFloat(f)
		return nil
	}

	if dst.Type() == reflect.TypeFor[time.Time]() {
		return fmt.Errorf("cannot store %T in a time.Time", value)
	}
	return fmt.Errorf("cannot store %T in %s", value, dst.Type())
}

// toInt reads any Go integer or whole float, or decimal text, as an int64:
// drivers and JSON hand back different number types for one column.
func toInt(value any) (int64, error) {
	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return v.Int(), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		if v.Uint() > math.MaxInt64 {
			return 0, fmt.Errorf("%d does not fit in an int64", v.Uint())
		}
		return int64(v.Uint()), nil
	case reflect.Float32, reflect.Float64:
		f := v.Float()
		if f != math.Trunc(f) || f < math.MinInt64 || f >= math.MaxInt64 {
			return 0, fmt.Errorf("%v is not a whole number", f)
		}
		return int64(f), nil
	case reflect.String:
		return strconv.ParseInt(v.String(), 10, 64)
	}
	return 0, fmt.Errorf("cannot use %T as a number", value)
}

// toFloat reads any Go number, or decimal text, as a float64.
func toFloat(value any) (float64, error) {
	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return float64(v.Int()), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return float64(v.Uint()), nil
	case reflect.Float32, reflect.Float64:
		return v.Float(), nil
	case reflect.String:
		return strconv.ParseFloat(v.String(), 64)
	}
	return 0, fmt.Errorf("cannot use %T as a number", value)
}

// ParseKey converts a primary key from a URL into the type of T's id field,
// so model.Find receives what the driver expects. A number has one
// spelling: "01" and "+1" are no ids, as the record 1 would then have several.
func ParseKey(t reflect.Type, raw string) (any, error) {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	path, ok := fieldIndex(t)["id"]
	if !ok {
		return nil, fmt.Errorf("model %s has no id field", t.Name())
	}

	key := reflect.New(t.FieldByIndex(path).Type).Elem()
	switch key.Kind() {
	case reflect.String:
		return raw, nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if err := assign(key, raw); err != nil {
			return nil, err
		}
		plain := ""
		if key.CanInt() {
			plain = strconv.FormatInt(key.Int(), 10)
		} else {
			plain = strconv.FormatUint(key.Uint(), 10)
		}
		if plain != raw {
			return nil, fmt.Errorf("%q is not an id", raw)
		}
		return key.Interface(), nil
	}

	// Types such as uuid.UUID parse themselves from text.
	if u, ok := key.Addr().Interface().(interface{ UnmarshalText([]byte) error }); ok {
		if err := u.UnmarshalText([]byte(raw)); err != nil {
			return nil, err
		}
		return key.Interface(), nil
	}
	return nil, fmt.Errorf("unsupported id type %s", key.Type())
}
