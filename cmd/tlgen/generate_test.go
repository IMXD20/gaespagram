package main

import (
	"bytes"
	"go/format"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReferenceSchemas(t *testing.T) {
	root := filepath.Join("..", "..", "schema", "definitions")
	paths := []string{}
	for _, name := range []string{"auth_key.tl", "sys_msgs.tl", "main_api.tl", "service.tl"} {
		paths = append(paths, filepath.Join(root, name))
	}
	entries, err := readSchemas(paths)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) < 2700 {
		t.Fatalf("only %d declarations parsed", len(entries))
	}
	first, err := generate("schema", entries)
	if err != nil {
		t.Fatal(err)
	}
	second, err := generate("schema", entries)
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) {
		t.Fatal("generation is not deterministic")
	}

	formatted, err := format.Source(first)
	if err != nil {
		t.Fatal(err)
	}
	checkedIn, err := os.ReadFile(filepath.Join(root, "..", "schema_gen.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(formatted, checkedIn) {
		t.Fatal("generated schema is stale; run go generate ./schema")
	}
}
func TestSchemaErrorsAndGenericQueryName(t *testing.T) {
	cases := []struct{ schema, contains string }{
		{"bad#00000001 flags:# x:flags.32?int = Bad;", "invalid flag"},
		{"bad#00000001 x:flags.0?int = Bad;", "invalid flag"},
		{"bad#00000001 x:int = Bad;\nother#00000001 = Other;", "conflicting constructor"},
		{"bad nonsense declaration;", "unsupported declaration"},
	}
	for _, tc := range cases {
		p := filepath.Join(t.TempDir(), "schema.tl")
		if err := os.WriteFile(p, []byte(tc.schema), 0600); err != nil {
			t.Fatal(err)
		}
		_, err := readSchemas([]string{p})
		if err == nil || !strings.Contains(err.Error(), tc.contains) {
			t.Fatalf("%q: %v", tc.schema, err)
		}
	}
	p := filepath.Join(t.TempDir(), "generic.tl")
	if err := os.WriteFile(p, []byte("---functions---\nwrap#00000001 {X:Type} method:!X = X;\n"), 0600); err != nil {
		t.Fatal(err)
	}
	entries, err := readSchemas([]string{p})
	if err != nil {
		t.Fatal(err)
	}
	generated, err := generate("example", entries)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(generated), "x.Method.DecodeResponse(d)") {
		t.Fatal("generic result did not use its query field")
	}
}
