package compiler

import (
	"fmt"
	"go/token"
	"os/exec"
	"path"
	"slices"
	"strings"
	"sync"
)

type standardLibrary struct {
	paths []string
	short map[string][]string
}

// Query the active toolchain once. Only packages referenced in the program
// need export data or generated Go imports.
var loadStandardLibrary = sync.OnceValues(func() (*standardLibrary, error) {
	data, err := exec.Command("go", "list", "std").Output()
	if err != nil {
		return nil, fmt.Errorf("cannot list Go standard library: %w", err)
	}
	lib := &standardLibrary{short: map[string][]string{}}
	for _, p := range strings.Fields(string(data)) {
		if strings.Contains("/"+p+"/", "/internal/") || strings.HasPrefix(p, "vendor/") {
			continue
		}
		lib.paths = append(lib.paths, p)
		base := path.Base(p)
		lib.short[base] = append(lib.short[base], p)
	}
	slices.Sort(lib.paths)
	return lib, nil
})

// StandardPackages lists public Go import paths available on this platform.
func StandardPackages() ([]string, error) {
	lib, err := loadStandardLibrary()
	if err != nil {
		return nil, err
	}
	return slices.Clone(lib.paths), nil
}

// A local or explicit alias takes precedence over implicit package names.
// Dotted paths let callers disambiguate packages like math/rand and crypto/rand.
func (c *compiler) goMember(root string) (string, string) {
	c.expect(".")
	member := c.ident()
	if alias := c.goPackages.paths[root]; alias != "" {
		return alias, member
	}
	parts := []string{root}
	for !token.IsExported(member) && c.take(".") {
		parts = append(parts, member)
		member = c.ident()
	}
	if parts[0] == "std" {
		parts = parts[1:]
	}
	p := strings.Join(parts, "/")
	lib, err := loadStandardLibrary()
	if err != nil {
		fail(c.start, "%v", err)
	}
	if _, found := slices.BinarySearch(lib.paths, p); found {
		return p, member
	}
	matches := lib.short[p]
	if len(matches) == 1 {
		return matches[0], member
	}
	if len(matches) > 1 {
		fail(c.start, "ambiguous package %q, use a dotted path or alias for %s", p, strings.Join(matches, ", "))
	}
	fail(c.start, "unknown standard package %q, declare an alias for external packages", p)
	return "", ""
}
