package mcpserver

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/veermshah/cambrian/internal/sim"
)

// shape describes a type by its JSON field names and kinds, recursively,
// so two independently declared structs can be compared.
func shape(t reflect.Type, seen map[reflect.Type]bool) string {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.Slice, reflect.Array:
		return "[" + shape(t.Elem(), seen) + "]"
	case reflect.Map:
		return "map[" + t.Key().Kind().String() + "]" + shape(t.Elem(), seen)
	case reflect.Interface:
		return "any"
	case reflect.Struct:
		if seen[t] {
			return t.Name()
		}
		seen[t] = true
		var fields []string
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			if name == "-" || !f.IsExported() {
				continue
			}
			fields = append(fields, name+":"+shape(f.Type, seen))
		}
		sort.Strings(fields)
		return "{" + strings.Join(fields, " ") + "}"
	default:
		return t.Kind().String()
	}
}

// TestBundleSchemaInSync fails when internal/sim/bundle.go changes and
// this package's mirror does not.
func TestBundleSchemaInSync(t *testing.T) {
	want := shape(reflect.TypeOf(sim.Bundle{}), map[reflect.Type]bool{})
	got := shape(reflect.TypeOf(Bundle{}), map[reflect.Type]bool{})
	if got != want {
		t.Fatalf("mcpserver.Bundle has drifted from sim.Bundle\nsim:       %s\nmcpserver: %s", want, got)
	}
}

// TestRecordedBundlesDecodeStrictly checks that every recorded bundle
// decodes with no unknown fields, so nothing in the data is dropped.
func TestRecordedBundlesDecodeStrictly(t *testing.T) {
	for _, f := range []string{"sim-7-offline.json", "sample.json"} {
		raw, err := os.ReadFile(filepath.Join(runsDir(t), f))
		if err != nil {
			t.Fatal(err)
		}
		dec := json.NewDecoder(strings.NewReader(string(raw)))
		dec.DisallowUnknownFields()
		var b Bundle
		if err := dec.Decode(&b); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
}
