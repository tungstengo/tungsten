package lg

import (
	"fmt"
	"reflect"
	"strconv"
	"time"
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

	i, ok := fieldIndex(v.Type())[column]
	if !ok {
		return fmt.Errorf("model %s has no field for column %q", v.Type().Name(), column)
	}
	return assign(v.Field(i), value)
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

func toInt(value any) (int64, error) {
	switch n := value.(type) {
	case int:
		return int64(n), nil
	case int64:
		return n, nil
	case float64:
		if n != float64(int64(n)) {
			return 0, fmt.Errorf("%v is not a whole number", n)
		}
		return int64(n), nil
	case string:
		return strconv.ParseInt(n, 10, 64)
	}
	return 0, fmt.Errorf("cannot use %T as a number", value)
}

func toFloat(value any) (float64, error) {
	switch n := value.(type) {
	case float64:
		return n, nil
	case int64:
		return float64(n), nil
	case int:
		return float64(n), nil
	case string:
		return strconv.ParseFloat(n, 64)
	}
	return 0, fmt.Errorf("cannot use %T as a number", value)
}

// ParseKey converts a primary key from a URL into the type of T's id field,
// so model.Find receives what the driver expects.
func ParseKey(t reflect.Type, raw string) (any, error) {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	i, ok := fieldIndex(t)["id"]
	if !ok {
		return nil, fmt.Errorf("model %s has no id field", t.Name())
	}

	key := reflect.New(t.Field(i).Type).Elem()
	switch key.Kind() {
	case reflect.String:
		return raw, nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if err := assign(key, raw); err != nil {
			return nil, err
		}
		return key.Interface(), nil
	}

	// Types such as uuid.UUID parse themselves from text...
	if u, ok := key.Addr().Interface().(interface{ UnmarshalText([]byte) error }); ok {
		if err := u.UnmarshalText([]byte(raw)); err != nil {
			return nil, err
		}
		return key.Interface(), nil
	}
	return nil, fmt.Errorf("unsupported id type %s", key.Type())
}
