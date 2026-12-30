package compiler

import (
	"embed"
	"strconv"
)

//go:embed std/*.asm2
var modules embed.FS

// StandardModule resolves the reserved module names without touching disk.
// The language server uses the same sources to discover exported keywords.
func StandardModule(quoted string) (path, source string, ok bool) {
	n, err := strconv.Unquote(quoted)
	if err != nil {
		return
	}
	switch n {
	case "std/list", "std/math", "std/text":
		path = n + ".asm2"
		data, err := modules.ReadFile(path)
		return path, string(data), err == nil
	}
	return
}
