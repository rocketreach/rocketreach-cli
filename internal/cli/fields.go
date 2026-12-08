package cli

import (
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"
)

// setByJSONName sets the field of the struct pointed to by dst whose JSON tag
// is name, parsing values into the field's type. This lets one code path fill
// any generated request type from flags, --filter pairs, or CSV columns.
//
// Supported field types are pointers to string, int, bool (and named types
// based on them, such as enums) and pointers to slices of those. Enum values
// are checked with the generated Valid() method.
func setByJSONName(dst any, name string, values []string) error {
	v := reflect.ValueOf(dst).Elem()
	t := v.Type()
	for i := 0; i < t.NumField(); i++ {
		if jsonName(t.Field(i)) == name {
			if err := setValue(v.Field(i), values); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			return nil
		}
	}
	return fmt.Errorf("unknown field %q", name)
}

func setValue(fv reflect.Value, values []string) error {
	ft := fv.Type()
	if ft.Kind() != reflect.Pointer {
		return fmt.Errorf("unsupported field type %s", ft)
	}
	elem := ft.Elem()
	if elem.Kind() == reflect.Slice {
		s := reflect.MakeSlice(elem, 0, len(values))
		if !fv.IsNil() {
			s = fv.Elem()
		}
		for _, raw := range values {
			x, err := parseScalar(elem.Elem(), raw)
			if err != nil {
				return err
			}
			s = reflect.Append(s, x)
		}
		p := reflect.New(elem)
		p.Elem().Set(s)
		fv.Set(p)
		return nil
	}
	if len(values) != 1 {
		return fmt.Errorf("takes a single value, got %d", len(values))
	}
	x, err := parseScalar(elem, values[0])
	if err != nil {
		return err
	}
	p := reflect.New(elem)
	p.Elem().Set(x)
	fv.Set(p)
	return nil
}

func parseScalar(t reflect.Type, s string) (reflect.Value, error) {
	v := reflect.New(t).Elem()
	switch t.Kind() {
	case reflect.String:
		v.SetString(s)
	case reflect.Int, reflect.Int32, reflect.Int64:
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return v, fmt.Errorf("%q is not an integer", s)
		}
		v.SetInt(n)
	case reflect.Bool:
		b, err := strconv.ParseBool(s)
		if err != nil {
			return v, fmt.Errorf("%q is not true or false", s)
		}
		v.SetBool(b)
	default:
		return v, fmt.Errorf("unsupported field type %s", t)
	}
	if e, ok := v.Interface().(interface{ Valid() bool }); ok && !e.Valid() {
		return v, fmt.Errorf("invalid value %q", s)
	}
	return v, nil
}

// settableFields lists the JSON names of the fields setByJSONName can set.
func settableFields(t reflect.Type) []string {
	var names []string
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		ft := f.Type
		if ft.Kind() != reflect.Pointer {
			continue
		}
		et := ft.Elem()
		if et.Kind() == reflect.Slice {
			et = et.Elem()
		}
		switch et.Kind() {
		case reflect.String, reflect.Int, reflect.Int32, reflect.Int64, reflect.Bool:
			if n := jsonName(f); n != "" && !strings.HasSuffix(n, "_ext_url") {
				names = append(names, n)
			}
		}
	}
	sort.Strings(names)
	return names
}

func jsonName(f reflect.StructField) string {
	name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
	return name
}

// applyFilters applies repeatable "field=value" pairs to dst.
func applyFilters(dst any, filters []string) error {
	grouped := map[string][]string{}
	var order []string
	for _, f := range filters {
		k, v, ok := strings.Cut(f, "=")
		k = strings.TrimSpace(k)
		if !ok || k == "" {
			return usageError("--filter %q: expected field=value", f)
		}
		if _, seen := grouped[k]; !seen {
			order = append(order, k)
		}
		grouped[k] = append(grouped[k], v)
	}
	for _, k := range order {
		if err := setByJSONName(dst, k, grouped[k]); err != nil {
			return usageError("--filter %v", err)
		}
	}
	return nil
}

// wrapList formats names as a comma-separated list wrapped for help text.
func wrapList(names []string, indent string, width int) string {
	var b strings.Builder
	line := indent
	for i, n := range names {
		item := n
		if i < len(names)-1 {
			item += ","
		}
		if len(line)+len(item)+1 > width && line != indent {
			b.WriteString(strings.TrimRight(line, " ") + "\n")
			line = indent
		}
		line += item + " "
	}
	b.WriteString(strings.TrimRight(line, " "))
	return b.String()
}
