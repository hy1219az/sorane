// Round-trip harness: fills generated Go structs from fixtures.json
// (canonical dumps produced by the thriftpy2 oracle), serializes them with
// TCompact, and dumps Go's parse of the oracle's bytes for comparison.
package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"github.com/apache/thrift/lib/go/thrift"

	gen "linedaemon/gen/linedaemon/thrift/line"
)

var root = findRoot()

func findRoot() string {
	dir, _ := os.Getwd()
	for i := 0; i < 6; i++ {
		if _, err := os.Stat(filepath.Join(dir, "fixtures.json")); err == nil {
			return dir
		}
		dir = filepath.Dir(dir)
	}
	return "."
}

func goName(idl string) string {
	parts := strings.Split(idl, "_")
	for i, p := range parts {
		if p == "" {
			continue
		}
		parts[i] = strings.ToUpper(p[:1]) + p[1:]
	}
	return strings.Join(parts, "")
}

// registry of args/result types by IDL name, built from the generated package
// via a static list of constructors (names normalized from the IDL).
var registry = map[string]func() any{}

func register(idl string, ctor func() any) { registry[idl] = ctor }

func thriftTagName(f reflect.StructField) string {
	tag := f.Tag.Get("thrift")
	if tag == "" {
		return ""
	}
	return strings.Split(tag, ",")[0]
}

func fillValue(v reflect.Value, data any) error {
	if v.Kind() == reflect.Pointer {
		nv := reflect.New(v.Type().Elem())
		if err := fillValue(nv.Elem(), data); err != nil {
			return err
		}
		v.Set(nv)
		return nil
	}
	switch v.Kind() {
	case reflect.Bool:
		v.SetBool(data.(bool))
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		v.SetInt(int64(data.(float64)))
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		v.SetUint(uint64(data.(float64)))
	case reflect.Float32, reflect.Float64:
		v.SetFloat(data.(float64))
	case reflect.String:
		v.SetString(data.(string))
	case reflect.Slice:
		if v.Type().Elem().Kind() == reflect.Uint8 {
			s := data.(string)
			raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(s, "b64:"))
			if err != nil {
				return err
			}
			v.SetBytes(raw)
			return nil
		}
		arr := data.([]any)
		slice := reflect.MakeSlice(v.Type(), len(arr), len(arr))
		for i, e := range arr {
			if err := fillValue(slice.Index(i), e); err != nil {
				return err
			}
		}
		v.Set(slice)
	case reflect.Map:
		pairs := data.([]any)
		m := reflect.MakeMap(v.Type())
		for _, p := range pairs {
			kv := p.([]any)
			k := reflect.New(v.Type().Key()).Elem()
			if err := fillValue(k, kv[0]); err != nil {
				return err
			}
			val := reflect.New(v.Type().Elem()).Elem()
			if err := fillValue(val, kv[1]); err != nil {
				return err
			}
			m.SetMapIndex(k, val)
		}
		v.Set(m)
	case reflect.Struct:
		obj := data.(map[string]any)
		t := v.Type()
		for i := 0; i < t.NumField(); i++ {
			name := thriftTagName(t.Field(i))
			raw, ok := obj[name]
			if !ok {
				continue
			}
			if err := fillValue(v.Field(i), raw); err != nil {
				return fmt.Errorf("field %s: %w", name, err)
			}
		}
	default:
		return fmt.Errorf("unsupported kind %s", v.Kind())
	}
	return nil
}

func dumpValue(v reflect.Value) any {
	if v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return nil
		}
		return dumpValue(v.Elem())
	}
	switch v.Kind() {
	case reflect.Bool:
		return v.Bool()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return v.Int()
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return int64(v.Uint())
	case reflect.Float32, reflect.Float64:
		return v.Float()
	case reflect.String:
		return v.String()
	case reflect.Slice:
		if v.Type().Elem().Kind() == reflect.Uint8 {
			return "b64:" + base64.StdEncoding.EncodeToString(v.Bytes())
		}
		out := []any{}
		for i := 0; i < v.Len(); i++ {
			out = append(out, dumpValue(v.Index(i)))
		}
		return out
	case reflect.Map:
		type pair struct {
			k string
			v any
		}
		pairs := []pair{}
		for _, k := range v.MapKeys() {
			kd := dumpValue(k)
			pairs = append(pairs, pair{fmt.Sprintf("%v", kd), []any{kd, dumpValue(v.MapIndex(k))}})
		}
		sort.Slice(pairs, func(i, j int) bool { return pairs[i].k < pairs[j].k })
		out := []any{}
		for _, p := range pairs {
			out = append(out, p.v)
		}
		return out
	case reflect.Struct:
		out := map[string]any{}
		t := v.Type()
		for i := 0; i < t.NumField(); i++ {
			name := thriftTagName(t.Field(i))
			fv := v.Field(i)
			if fv.Kind() == reflect.Pointer && fv.IsNil() {
				continue
			}
			if fv.Kind() != reflect.Struct && fv.Kind() != reflect.Pointer && fv.IsZero() {
				continue
			}
			dv := dumpValue(fv)
			if m, ok := dv.(map[string]any); ok && len(m) == 0 {
				continue // empty struct == absent
			}
			out[name] = dv
		}
		return out
	}
	return fmt.Sprintf("%v", v)
}

func serialize(obj any) ([]byte, error) {
	buf := thrift.NewTMemoryBuffer()
	proto := thrift.NewTCompactProtocol(buf)
	w, ok := obj.(interface {
		Write(thrift.TProtocol) error
	})
	if !ok {
		return nil, fmt.Errorf("%T has no Write", obj)
	}
	if err := w.Write(proto); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func parse(obj any, data []byte) error {
	buf := thrift.NewTMemoryBuffer()
	buf.Buffer = bytes.NewBuffer(data)
	proto := thrift.NewTCompactProtocol(buf)
	r, ok := obj.(interface {
		Read(thrift.TProtocol) error
	})
	if !ok {
		return fmt.Errorf("%T has no Read", obj)
	}
	return r.Read(proto)
}

func main() {
	raw, err := os.ReadFile(filepath.Join(root, "fixtures.json"))
	if err != nil {
		panic(err)
	}
	fixtures := map[string]any{}
	if err := json.Unmarshal(raw, &fixtures); err != nil {
		panic(err)
	}
	names := []string{}
	for n := range fixtures {
		names = append(names, n)
	}
	sort.Strings(names)
	if err := os.MkdirAll(filepath.Join(root, "go_bytes"), 0o755); err != nil {
		panic(err)
	}
	goDump := map[string]any{}
	failures := 0
	for _, name := range names {
		ctor, ok := registry[name]
		if !ok {
			fmt.Println("NO TYPE", name)
			failures++
			continue
		}
		obj := ctor()
		rv := reflect.ValueOf(obj).Elem()
		if err := fillValue(rv, fixtures[name]); err != nil {
			fmt.Println("FILL FAIL", name, err)
			failures++
			continue
		}
		b, err := serialize(obj)
		if err != nil {
			fmt.Println("WRITE FAIL", name, err)
			failures++
			continue
		}
		os.WriteFile(filepath.Join(root, "go_bytes", name+".bin"), b, 0o644)
		oracleBytes, err := os.ReadFile(filepath.Join(root, "oracle_bytes", name+".bin"))
		if err != nil {
			fmt.Println("NO ORACLE BYTES", name)
			failures++
			continue
		}
		obj2 := ctor()
		if err := parse(obj2, oracleBytes); err != nil {
			fmt.Println("READ FAIL", name, err)
			failures++
			continue
		}
		goDump[name] = dumpValue(reflect.ValueOf(obj2).Elem())
	}
	out, _ := json.MarshalIndent(goDump, "", " ")
	os.WriteFile(filepath.Join(root, "go_dump.json"), out, 0o644)
	fmt.Printf("processed %d structs, %d failures\n", len(names), failures)
	if failures > 0 {
		os.Exit(1)
	}
}

var _ = strconv.Itoa
var _ = gen.NewSendMessageArgs
