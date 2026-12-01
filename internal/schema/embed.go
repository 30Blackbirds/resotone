package schema

import (
	"embed"
	"fmt"
	"io/fs"
	"sort"
	"strings"
)

// schemaFiles embeds the code-defined content schema (block library + doc-types)
// so the binary carries it without a filesystem dependency (distroless).
//
//go:embed schemas
var schemaFiles embed.FS

// packFiles embeds optional doc-type packs, one directory per pack with a
// types/ folder. A pack is part of the binary but inert: it is registered only
// when named in RESONANS_SCHEMA_PACKS, so a default boot serves exactly the
// types in schemas/.
//
//go:embed packs
var packFiles embed.FS

// DefaultRegistry loads the embedded schema.
func DefaultRegistry() (*Registry, error) {
	return RegistryWithPacks(nil)
}

// PackNames lists the embedded packs, sorted.
func PackNames() []string {
	entries, err := fs.ReadDir(packFiles, "packs")
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	return names
}

// RegistryWithPacks loads the embedded schema plus the named packs. An unknown
// pack name is an error that lists the known ones.
func RegistryWithPacks(packs []string) (*Registry, error) {
	sub, err := fs.Sub(schemaFiles, "schemas")
	if err != nil {
		return nil, err
	}
	var extra []fs.FS
	for _, name := range packs {
		p, err := fs.Sub(packFiles, "packs/"+name)
		if err != nil || !validPackName(name) {
			return nil, unknownPack(name)
		}
		if _, err := fs.Stat(p, "types"); err != nil {
			return nil, unknownPack(name)
		}
		extra = append(extra, p)
	}
	return Load(sub, extra...)
}

func validPackName(name string) bool {
	return name != "" && !strings.ContainsAny(name, "/\\.")
}

func unknownPack(name string) error {
	return fmt.Errorf("schema: unknown pack %q (known: %s)", name, strings.Join(PackNames(), ", "))
}
