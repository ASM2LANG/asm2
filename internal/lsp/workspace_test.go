package lsp

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWorkspace(t *testing.T) {
	dir := t.TempDir()
	path := func(name string) string { return filepath.Join(dir, name+".asm2") }
	uri := func(name string) string { return fileURI(path(name)) }
	for name, text := range map[string]string{
		"main":   "import \"helper.asm2\";\ncall boost();\nshow!(4);",
		"helper": "import “shared.asm2”;\nfn boost[] (show!(3);)",
		"shared": "macro show[x] (print $x;)",
		"other":  "fn private[] ()",
	} {
		if err := os.WriteFile(path(name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	w := workspace{}
	w.scan(fileURI(dir))
	w.resolve()
	if len(w.entries()) != 2 {
		t.Fatal(w.entries())
	}
	if r := w.checkEntry(path("main")); r.file != "" {
		t.Fatal(r)
	}
	for _, tc := range []struct {
		p    position
		name string
	}{
		{position{0, 10}, "helper"}, {position{1, 6}, "helper"}, {position{2, 2}, "shared"},
	} {
		def, ok := w.query(uri("main"), "textDocument/definition", tc.p).(object)
		if !ok || def["uri"] != uri(tc.name) {
			t.Fatal(tc, def)
		}
	}
	if r := w.references(uri("shared"), position{0, 8}, false); len(r) != 2 {
		t.Fatal(r)
	}
	if len(w.symbols("sho")) != 1 {
		t.Fatal(w.symbols(""))
	}
	if w.query(uri("main"), "textDocument/hover", position{2, 2}) == nil {
		t.Fatal("no imported macro hover")
	}
	found := false
	for _, item := range w.query(uri("main"), "textDocument/completion", position{}).([]object) {
		if item["label"] == "show" {
			found = true
		}
		if item["label"] == "private" {
			t.Fatal("unrelated symbol leaked")
		}
	}
	if !found {
		t.Fatal("no macro completion")
	}
	w[path("helper")] = parseFile(uri("helper"), "import \"shared.asm2\";\nfn boost[] (print unknown;)")
	if r := w.checkEntry(path("main")); r.file != path("helper") {
		t.Fatal(r)
	}
	w.disk(path("helper"))
	if r := w.checkEntry(path("main")); r.file != "" {
		t.Fatal(r)
	}
}

func TestKeywordCompletion(t *testing.T) {
	uri := fileURI(filepath.Join(t.TempDir(), "main.asm2"))
	f := parseFile(uri, `import "std/list";
keyword pos, [%s] (say %s;)
collect xs, i in [1,2];
pos xs;`)
	items := f.inspect("textDocument/completion", position{3, 0}, nil).([]object)
	want := map[string]bool{"pos": true, "sorted": true, "xs": true}
	for _, item := range items {
		delete(want, item["label"].(string))
	}
	if len(want) > 0 {
		t.Fatalf("missing %v", want)
	}
	if f.inspect("textDocument/definition", position{3, 1}, nil) == nil {
		t.Fatal("missing keyword definition")
	}
}
