// Package lsp serves the asm2 editor protocol over framed JSON-RPC on stdio.
package lsp

import (
	"asm2/lang/compiler"
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
	"time"
)

type object = map[string]any
type message struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params struct {
		TextDocument struct {
			URI, Text string
			Version   int
		}
		ContentChanges   []struct{ Text string }
		Position         position
		RootURI          string
		WorkspaceFolders []struct{ URI string }
		Changes          []struct {
			URI  string
			Type int
		}
		Query   string
		Context struct{ IncludeDeclaration bool }
	}
}

type document struct {
	version int
}
type server struct {
	out        io.Writer
	mu         sync.Mutex
	docs       map[string]*document
	shutdown   bool
	files      workspace
	published  map[string]bool
	checked    map[string]entryCheck
	generation int
	timer      *time.Timer
}

func read(r *bufio.Reader) (message, error) {
	var m message
	size := -1
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return m, err
		}
		if strings.TrimSpace(line) == "" {
			break
		}
		k, v, _ := strings.Cut(line, ":")
		if strings.EqualFold(k, "Content-Length") {
			size, err = strconv.Atoi(strings.TrimSpace(v))
			if err != nil {
				return m, err
			}
		}
	}
	if size < 0 || size > 32<<20 {
		return m, fmt.Errorf("invalid LSP content length %d", size)
	}
	data := make([]byte, size)
	if _, err := io.ReadFull(r, data); err != nil {
		return m, err
	}
	err := json.Unmarshal(data, &m)
	return m, err
}
func (s *server) send(v object) error {
	v["jsonrpc"] = "2.0"
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(s.out, "Content-Length: %d\r\n\r\n%s", len(data), data)
	return err
}

func Serve(in io.Reader, out io.Writer) error {
	r := bufio.NewReader(in)
	s := &server{out: out, files: workspace{}, docs: map[string]*document{}}
	defer func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.shutdown = true
		if s.timer != nil {
			s.timer.Stop()
		}
		s.docs = nil
	}()
	for {
		m, err := read(r)
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if m.Method == "exit" {
			return nil
		}
		s.mu.Lock()
		err = s.handle(m)
		s.mu.Unlock()
		if err != nil {
			return err
		}
	}
}

func (s *server) handle(m message) error {
	td := m.Params.TextDocument
	uri := td.URI
	d := s.docs[uri]
	var result any
	switch m.Method {
	case "initialize":
		if len(m.Params.WorkspaceFolders) == 0 {
			s.files.scan(m.Params.RootURI)
		}
		for _, folder := range m.Params.WorkspaceFolders {
			s.files.scan(folder.URI)
		}
		s.files.resolve()
		result = object{"capabilities": object{
			"referencesProvider": true, "workspaceSymbolProvider": true, "positionEncoding": "utf-16", "textDocumentSync": 1,
			"hoverProvider": true, "definitionProvider": true, "documentSymbolProvider": true,
			"completionProvider": object{"triggerCharacters": []string{"@"}},
		}, "serverInfo": object{"name": "asm2"}}
	case "initialized":
		if len(s.files) > 0 {
			s.schedule()
		}
	case "textDocument/references":
		result = s.files.references(uri, m.Params.Position, m.Params.Context.IncludeDeclaration)
	case "workspace/symbol":
		result = s.files.symbols(m.Params.Query)
	case "workspace/didChangeWatchedFiles":
		for _, event := range m.Params.Changes {
			if s.docs[event.URI] != nil {
				continue
			}
			path := filePath(event.URI)
			if event.Type == 3 {
				delete(s.files, path)
			} else {
				s.files.disk(path)
			}
		}
		s.schedule()
	case "shutdown":
		s.shutdown = true
	case "textDocument/didOpen", "textDocument/didChange":
		text := td.Text
		if m.Method == "textDocument/didChange" {
			changes := m.Params.ContentChanges
			if len(changes) == 0 {
				return nil
			}
			text = changes[len(changes)-1].Text
		}
		s.docs[uri] = &document{version: td.Version}
		s.files[filePath(uri)] = parseFile(uri, text)
		s.schedule()
		return nil
	case "textDocument/didClose":
		if d != nil {
			delete(s.docs, uri)
			delete(s.published, uri)
			s.files.disk(filePath(uri))
			s.schedule()
			return s.publish(uri, []object{})
		}
		return nil
	case "textDocument/hover", "textDocument/definition", "textDocument/documentSymbol", "textDocument/completion":
		if d != nil {
			result = s.files.query(uri, m.Method, m.Params.Position)
		}
	default:
		if m.ID == nil {
			return nil
		}
		return s.send(object{"id": m.ID, "error": object{"code": -32601, "message": "Method not found"}})
	}
	if m.ID == nil {
		return nil
	}
	return s.send(object{"id": m.ID, "result": result})
}

func (s *server) publish(uri string, diags []object) error {
	params := object{"uri": uri, "diagnostics": diags}
	if d := s.docs[uri]; d != nil {
		params["version"] = d.version
	}
	return s.send(object{"method": "textDocument/publishDiagnostics", "params": params})
}

func check(uri, text string) []object {
	_, err := compiler.Compile(uri, text)
	return diagnostic(text, err)
}
func diagnostic(text string, err error) []object {
	if err == nil {
		return []object{}
	}
	p := position{}
	msg := err.Error()
	if e, ok := err.(*compiler.Error); ok {
		p = fromColumn(strings.Split(text, "\n"), e.Line, e.Column)
		msg = e.Message
	}
	end := p
	for _, tok := range tokens(text) {
		if tok.Start == p {
			end = tok.End
			break
		}
	}
	return []object{{"range": span{p, end}, "severity": 1, "source": "asm2", "message": msg}}
}
