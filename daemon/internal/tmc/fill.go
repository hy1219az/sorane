package tmc

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"
)

// Fill maps a decoded TMC field-id tree onto a generated thrift struct,
// using the `thrift:"name,id,..."` tags as the field-id source. It is
// the Go counterpart of linejs's rename_data for the TMC path.
func Fill(tree map[int]any, out any) error {
	rv := reflect.ValueOf(out)
	if rv.Kind() != reflect.Pointer || rv.IsNil() {
		return fmt.Errorf("tmc fill: out must be a non-nil pointer")
	}
	return fillStruct(tree, rv.Elem())
}

func fillStruct(tree map[int]any, st reflect.Value) error {
	t := st.Type()
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		tag := f.Tag.Get("thrift")
		if tag == "" {
			continue
		}
		parts := strings.Split(tag, ",")
		if len(parts) < 2 {
			continue
		}
		id, err := strconv.Atoi(parts[1])
		if err != nil {
			continue
		}
		val, ok := tree[id]
		if !ok || val == nil {
			continue
		}
		if err := setValue(st.Field(i), val); err != nil {
			return fmt.Errorf("tmc fill field %s (id %d): %w", f.Name, id, err)
		}
	}
	return nil
}

func isIntKind(k reflect.Kind) bool {
	switch k {
	case reflect.Int, reflect.Int8, reflect.Int16,
		reflect.Int32, reflect.Int64:
		return true
	}
	return false
}

func setValue(dst reflect.Value, val any) error {
	switch dst.Kind() {
	case reflect.Pointer:
		nv := reflect.New(dst.Type().Elem())
		if err := setValue(nv.Elem(), val); err != nil {
			return err
		}
		dst.Set(nv)
		return nil
	case reflect.Struct:
		m, ok := val.(map[int]any)
		if !ok {
			return fmt.Errorf("want struct tree, got %T", val)
		}
		return fillStruct(m, dst)
	case reflect.String:
		switch v := val.(type) {
		case string:
			dst.SetString(v)
		case []byte:
			dst.SetString(string(v))
		case int64:
			dst.SetString(strconv.FormatInt(v, 10))
		default:
			return fmt.Errorf("want string, got %T", val)
		}
		return nil
	case reflect.Bool:
		b, ok := val.(bool)
		if !ok {
			return fmt.Errorf("want bool, got %T", val)
		}
		dst.SetBool(b)
		return nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n, ok := val.(int64)
		if !ok {
			return fmt.Errorf("want int, got %T", val)
		}
		dst.SetInt(n)
		return nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		n, ok := val.(int64)
		if !ok {
			return fmt.Errorf("want int, got %T", val)
		}
		dst.SetUint(uint64(n))
		return nil
	case reflect.Float64, reflect.Float32:
		f, ok := val.(float64)
		if !ok {
			return fmt.Errorf("want float, got %T", val)
		}
		dst.SetFloat(f)
		return nil
	case reflect.Slice:
		if dst.Type().Elem().Kind() == reflect.Uint8 {
			switch v := val.(type) {
			case []byte:
				dst.SetBytes(v)
			case string:
				dst.SetBytes([]byte(v))
			default:
				return fmt.Errorf("want bytes, got %T", val)
			}
			return nil
		}
		arr, ok := val.([]any)
		if !ok {
			return fmt.Errorf("want list, got %T", val)
		}
		slice := reflect.MakeSlice(dst.Type(), 0, len(arr))
		for _, e := range arr {
			ev := reflect.New(dst.Type().Elem()).Elem()
			if err := setValue(ev, e); err != nil {
				return err
			}
			slice = reflect.Append(slice, ev)
		}
		dst.Set(slice)
		return nil
	case reflect.Map:
		out := reflect.MakeMapWithSize(dst.Type(), 0)
		put := func(k, v any) error {
			kv := reflect.New(dst.Type().Key()).Elem()
			// TMC decodes map keys as strings ("%v" of the
			// decoded key); integer-keyed maps need the key
			// parsed back. (This is what broke sync: the
			// operationResponse's globalEvents.events is a
			// map<i32, GlobalEvent> whose keys arrived as
			// strings, and Fill died on the first one.)
			if s, isStr := k.(string); isStr && isIntKind(dst.Type().Key().Kind()) {
				n, err := strconv.ParseInt(s, 10, 64)
				if err != nil {
					return fmt.Errorf("map key %q: %w", s, err)
				}
				kv.SetInt(n)
			} else if err := setValue(kv, k); err != nil {
				return err
			}
			vv := reflect.New(dst.Type().Elem()).Elem()
			if err := setValue(vv, v); err != nil {
				return err
			}
			out.SetMapIndex(kv, vv)
			return nil
		}
		switch m := val.(type) {
		case map[string]any:
			for k, v := range m {
				if err := put(k, v); err != nil {
					return err
				}
			}
		case map[int]any:
			for k, v := range m {
				if err := put(int64(k), v); err != nil {
					return err
				}
			}
		default:
			return fmt.Errorf("want map, got %T", val)
		}
		dst.Set(out)
		return nil
	}
	return fmt.Errorf("unsupported kind %s", dst.Kind())
}
