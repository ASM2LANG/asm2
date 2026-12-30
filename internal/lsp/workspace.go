package lsp

import (
	"asm2/lang/compiler"
	"fmt"
	"io/fs"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

func filePath(uri string) string {
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "file" {
		return uri
	}
	p := u.Path
	if runtime.GOOS == "windows" && len(p) > 2 && p[0] == '/' && p[2] == ':' {
		p = p[1:]
	}
	return filepath.Clean(filepath.FromSlash(p))
}
func fileURI(path string) string {
	p := filepath.ToSlash(path)
	if runtime.GOOS == "windows" {
		p = "/" + p
	}
	return (&url.URL{Scheme: "file", Path: p}).String()
}

type dependency struct {
	path string
	span
}
type file struct {
	uri, text string
	imports   []dependency
	exports   []symbol
	tokens    []token
	syms      []symbol
	scopes    []int
	blocks    []block
}
type workspace map[string]*file

func parseFile(uri, text string) *file {
	f := &file{uri: uri, text: text}
	if ext := filepath.Ext(filePath(uri)); ext == ".aon" || ext == ".ink" {
		f.syms, f.scopes, f.blocks = index(nil)
		return f
	}
	ts := tokens(text)
	f.tokens = ts
	f.syms, f.scopes, f.blocks = index(ts)
	for _, s := range f.syms {
		if s.scope == 0 {
			s.uri = uri
			f.exports = append(f.exports, s)
		}
	}
	for i, t := range ts {
		if t.text == "import" && i+1 < len(ts) {
			if _, src, ok := compiler.StandardModule(ts[i+1].text); ok {
				syms, _, _ := index(tokens(src))
				for _, s := range syms {
					if s.scope == 0 && s.kind == 12 {
						s.span = ts[i+1].span
						s.uri = uri
						f.syms = append(f.syms, s)
						f.exports = append(f.exports, s)
					}
				}
			} else if path, err := compiler.ImportPath(filePath(uri), ts[i+1].text); err == nil {
				f.imports = append(f.imports, dependency{path, ts[i+1].span})
			}
		}
	}
	return f
}

func (w workspace) disk(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		delete(w, path)
		return
	}
	w[path] = parseFile(fileURI(path), string(data))
}

func (w workspace) scan(uri string) {
	root := filePath(uri)
	if !filepath.IsAbs(root) {
		return
	}
	filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() && path != root && (strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules" || d.Name() == "vendor") {
			return filepath.SkipDir
		}
		if d.Type().IsRegular() && (filepath.Ext(path) == ".asm2" || filepath.Ext(path) == ".aon" || filepath.Ext(path) == ".ink") {
			w.disk(path)
		}
		return nil
	})
}

// Keep unopened dependencies available when the editor opens just a file
// or an import points outside the folder being watched.
func (w workspace) resolve() {
	var queue []*file
	for _, f := range w {
		queue = append(queue, f)
	}
	for len(queue) > 0 {
		f := queue[0]
		queue = queue[1:]
		for _, dep := range f.imports {
			if w[dep.path] != nil {
				continue
			}
			st, err := os.Stat(dep.path)
			if err != nil || !st.Mode().IsRegular() {
				continue
			}
			w.disk(dep.path)
			if next := w[dep.path]; next != nil {
				queue = append(queue, next)
			}
		}
	}
}

func (w workspace) related(path string) []string {
	seen := map[string]bool{}
	var paths []string
	var visit func(string)
	visit = func(p string) {
		if w[p] == nil || seen[p] {
			return
		}
		seen[p] = true
		paths = append(paths, p)
		for _, dep := range w[p].imports {
			visit(dep.path)
		}
	}
	visit(path)
	return paths
}

func (w workspace) symbols(query string) []object {
	result := []object{}
	for _, p := range slices.Sorted(maps.Keys(w)) {
		for _, s := range w[p].exports {
			if strings.Contains(strings.ToLower(s.text), strings.ToLower(query)) {
				result = append(result, object{"name": s.text, "kind": s.kind, "location": object{"uri": s.uri, "range": s.span}})
			}
		}
	}
	return result
}

func (w workspace) query(uri, method string, pos position) any {
	path := filePath(uri)
	f := w[path]
	if f == nil {
		return nil
	}
	if method == "textDocument/definition" {
		for _, dep := range f.imports {
			if dep.Start.Line == pos.Line && pos.Character >= dep.Start.Character && pos.Character <= dep.End.Character && w[dep.path] != nil {
				return object{"uri": w[dep.path].uri, "range": span{}}
			}
		}
	}
	return f.inspect(method, pos, w.external(path))
}

// All files assembled into an entry share declarations. Prefer direct
// dependencies when the same library belongs to several different entries.
func (w workspace) external(path string) []symbol {
	seen := map[string]bool{path: true}
	var out []symbol
	add := func(paths []string) {
		for _, p := range paths {
			if !seen[p] {
				seen[p] = true
				out = append(out, w[p].exports...)
			}
		}
	}
	add(w.related(path))
	for _, root := range w.entries() {
		paths := w.related(root)
		if slices.Contains(paths, path) {
			add(paths)
		}
	}
	return out
}

func (w workspace) references(uri string, p position, include bool) []object {
	result := []object{}
	target, ok := w.query(uri, "resolve", p).(symbol)
	if !ok {
		return result
	}
	for _, path := range slices.Sorted(maps.Keys(w)) {
		f := w[path]
		var external []symbol
		for _, tok := range f.tokens {
			if !tok.ident || tok.text != target.text {
				continue
			}
			if !include && f.uri == target.uri && tok.span == target.span {
				continue
			}
			if external == nil {
				external = w.external(path)
			}
			resolved, ok := f.inspect("resolve", tok.Start, external).(symbol)
			if ok && resolved.uri == target.uri && resolved.span == target.span {
				result = append(result, object{"uri": f.uri, "range": tok.span})
			}
		}
	}
	return result
}

// A workspace snapshot includes unsaved buffers. Recheck each entry point
// whose import graph changed, keeping diagnostics on the originating file.
func (w workspace) read(path string) ([]byte, error) {
	if f := w[path]; f != nil {
		return []byte(f.text), nil
	}
	return nil, fmt.Errorf("file not found")
}

func (w workspace) entries() []string {
	imported := map[string]bool{}
	for _, f := range w {
		for _, dep := range f.imports {
			imported[dep.path] = true
		}
	}
	var roots []string
	seen := map[string]bool{}
	paths := slices.Sorted(maps.Keys(w))
	add := func(p string) {
		roots = append(roots, p)
		for _, file := range w.related(p) {
			seen[file] = true
		}
	}
	for _, p := range paths {
		if !imported[p] {
			add(p)
		}
	}
	// An isolated cycle has no ordinary entry point.
	for _, p := range paths {
		if !seen[p] {
			add(p)
		}
	}
	return roots
}

type report struct {
	file        string
	diagnostics []object
}

func (w workspace) checkEntry(root string) report {
	var err error
	if filepath.Ext(root) == ".ink" {
		err = compiler.CheckInk(root, w[root].text)
	} else if filepath.Ext(root) == ".aon" {
		err = compiler.CheckAON(root, w[root].text)
	} else {
		_, err = compiler.CompileWithLoader(root, w[root].text, w.read)
	}
	if err == nil {
		return report{}
	}
	path := root
	if e, ok := err.(*compiler.Error); ok && w[e.File] != nil {
		path = e.File
	}
	return report{path, diagnostic(w[path].text, err)}
}

func (s *server) schedule() {
	if s.timer != nil {
		s.timer.Stop()
	}
	s.generation++
	generation := s.generation
	s.files.resolve()
	snapshot := maps.Clone(s.files)
	old := s.checked
	s.timer = time.AfterFunc(180*time.Millisecond, func() {
		checked := map[string]entryCheck{}
		for _, root := range snapshot.entries() {
			inputs := map[string]*file{}
			for _, p := range snapshot.related(root) {
				inputs[p] = snapshot[p]
			}
			previous, ok := old[root]
			if ok && maps.Equal(previous.inputs, inputs) {
				checked[root] = previous
				continue
			}
			s.mu.Lock()
			stale := s.generation != generation || s.shutdown
			s.mu.Unlock()
			if stale {
				return
			}
			checked[root] = entryCheck{inputs, snapshot.checkEntry(root)}
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.generation != generation || s.shutdown {
			return
		}
		s.checked = checked
		diagnostics := map[string][]object{}
		for uri := range s.docs {
			diagnostics[uri] = []object{}
		}
		for uri := range s.published {
			diagnostics[uri] = []object{}
		}
		for _, r := range checked {
			if r.file != "" {
				diagnostics[snapshot[r.file].uri] = r.diagnostics
			}
		}
		s.published = map[string]bool{}
		for uri, ds := range diagnostics {
			if len(ds) > 0 {
				s.published[uri] = true
			}
			s.publish(uri, ds)
		}
	})
}

type entryCheck struct {
	inputs map[string]*file
	report
}
