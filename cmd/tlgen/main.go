// tlgen generates typed Go codecs from Telegram TL schemas.
package main

import (
	"flag"
	"fmt"
	"go/format"
	"os"
)

func main() {
	out := flag.String("out", "schema_gen.go", "output file")
	pkg := flag.String("package", "schema", "output package")
	flag.Parse()
	if flag.NArg() == 0 {
		fmt.Fprintln(os.Stderr, "usage: tlgen [-out file] [-package name] schema.tl ...")
		os.Exit(2)
	}
	entries, err := readSchemas(flag.Args())
	if err != nil {
		fail(err)
	}
	source, err := generate(*pkg, entries)
	if err != nil {
		fail(err)
	}
	formatted, err := format.Source(source)
	if err != nil {
		fail(fmt.Errorf("format generated source: %w", err))
	}
	if err = os.WriteFile(*out, formatted, 0644); err != nil {
		fail(err)
	}
}
func fail(err error) { fmt.Fprintln(os.Stderr, err); os.Exit(1) }
