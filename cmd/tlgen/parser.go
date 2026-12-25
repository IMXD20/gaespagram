package main

import (
	"bufio"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
)

var declaration = regexp.MustCompile(`^([A-Za-z_][\w.]*)#([0-9a-fA-F]{1,8})\s*(.*?)\s*=\s*([^;]+);$`)
var conditional = regexp.MustCompile(`^([A-Za-z_][\w]*)\.([0-9]+)\?(.+)$`)
var identifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z_0-9]*$`)

type field struct {
	name, typ, flag string
	bit             int
}
type entry struct {
	name, id, result, section string
	fields                    []field
}

func readSchemas(paths []string) ([]entry, error) {
	var entries []entry
	seen := make(map[string]string)
	names := make(map[string]string)
	for _, path := range paths {
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		scanner := bufio.NewScanner(f)
		scanner.Buffer(make([]byte, 4096), 1024*1024)
		section, lineNo := "types", 0
		for scanner.Scan() {
			lineNo++
			line := strings.TrimSpace(strings.SplitN(scanner.Text(), "//", 2)[0])
			if line == "" {
				continue
			}
			if line == "---types---" {
				section = "types"
				continue
			}
			if line == "---functions---" {
				section = "functions"
				continue
			}
			switch line {
			case "int ? = Int;", "long ? = Long;", "double ? = Double;", "string ? = String;", "bytes = Bytes;", "int256 = Int256;":
				continue
			}
			m := declaration.FindStringSubmatch(line)
			if m == nil {
				f.Close()
				return nil, fmt.Errorf("%s:%d: unsupported declaration %q", path, lineNo, line)
			}
			id, err := strconv.ParseUint(m[2], 16, 32)
			if err != nil {
				f.Close()
				return nil, err
			}
			key := fmt.Sprintf("%08x", id)
			normalized := section + ":" + m[1] + " " + strings.Join(strings.Fields(m[3]), " ") + " = " + strings.TrimSpace(m[4])
			if old, ok := seen[key]; ok {
				if old != normalized {
					f.Close()
					return nil, fmt.Errorf("%s:%d: conflicting constructor #%s", path, lineNo, key)
				}
				continue
			}
			seen[key] = normalized
			e := entry{name: m[1], id: key, result: strings.TrimSpace(m[4]), section: section}
			flagNames := make(map[string]bool)
			for _, token := range strings.Fields(m[3]) {
				if token == "{X:Type}" {
					continue
				}
				parts := strings.SplitN(token, ":", 2)
				if len(parts) != 2 || !identifier.MatchString(parts[0]) {
					f.Close()
					return nil, fmt.Errorf("%s:%d: unsupported field %q", path, lineNo, token)
				}
				item := field{name: parts[0], typ: parts[1]}
				if item.typ == "#" {
					flagNames[item.name] = true
				} else if c := conditional.FindStringSubmatch(item.typ); c != nil {
					item.flag, item.typ = c[1], c[3]
					item.bit, err = strconv.Atoi(c[2])
					if err != nil || item.bit > 31 || !flagNames[item.flag] {
						f.Close()
						return nil, fmt.Errorf("%s:%d: invalid flag %q", path, lineNo, token)
					}
				}
				e.fields = append(e.fields, item)
			}
			goName := structName(e)
			if old, ok := names[goName]; ok {
				f.Close()
				return nil, fmt.Errorf("%s:%d: Go name collision %s with %s", path, lineNo, goName, old)
			}
			names[goName] = e.name
			entries = append(entries, e)
		}
		err = scanner.Err()
		f.Close()
		if err != nil {
			return nil, err
		}
	}
	return entries, nil
}

func exported(s string) string {
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == '_' || r == '.' })
	for i, p := range parts {
		if p != "" {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, "")
}
func structName(e entry) string {
	if e.section == "functions" {
		return "F" + exported(e.name)
	}
	return "C" + exported(e.name)
}
func typeName(s string) string { return "T" + exported(s) }
