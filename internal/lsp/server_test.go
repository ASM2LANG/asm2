package lsp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"
)

func TestSession(t *testing.T) {
	client, host := net.Pipe()
	defer client.Close()
	client.SetDeadline(time.Now().Add(8 * time.Second))
	done := make(chan error, 1)
	go func() { defer host.Close(); done <- Serve(host, host) }()
	r := bufio.NewReader(client)
	send := func(body string) {
		t.Helper()
		if _, err := fmt.Fprintf(client, "Content-Length: %d\r\n\r\n%s", len(body), body); err != nil {
			t.Fatal(err)
		}
	}
	receive := func() string {
		t.Helper()
		var n int
		line, err := r.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fmt.Sscanf(line, "Content-Length: %d", &n); err != nil {
			t.Fatal(err)
		}
		r.ReadString('\n')
		b, err := r.Peek(n)
		if err != nil || !json.Valid(b) {
			t.Fatalf("%s %v", b, err)
		}
		msg := string(b)
		r.Discard(n)
		return msg
	}
	send(`{"id":1,"method":"initialize"}`)
	if !strings.Contains(receive(), "definitionProvider") {
		t.Fatal("missing capabilities")
	}
	send(`{"method":"textDocument/didOpen","params":{"textDocument":{"uri":"file:///demo.asm2","version":1,"text":"var v, 1; print missing;"}}}`)
	if msg := receive(); !strings.Contains(msg, "unknown variable") {
		t.Fatal(msg)
	}
	send(`{"method":"textDocument/didChange","params":{"textDocument":{"uri":"file:///demo.asm2","version":2},"contentChanges":[{"text":"var v, 1; print v;"}]}}`)
	if msg := receive(); !strings.Contains(msg, `"diagnostics":[]`) {
		t.Fatal(msg)
	}
	send(`{"id":"def","method":"textDocument/definition","params":{"textDocument":{"uri":"file:///demo.asm2"},"position":{"line":0,"character":16}}}`)
	if msg := receive(); !strings.Contains(msg, `"character":4`) {
		t.Fatal(msg)
	}
	send(`{"id":2,"method":"shutdown"}`)
	if !strings.Contains(receive(), `"result":null`) {
		t.Fatal("shutdown")
	}
	send(`{"method":"exit"}`)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestIndex(t *testing.T) {
	source := "var count, 0;\nclosure bump[int x] (\n add count, x;\n)\ncall bump(2);"
	def := inspect("doc", source, "textDocument/definition", position{2, 6}).(object)
	if def["range"].(span).Start != (position{0, 4}) {
		t.Fatal(def)
	}
	if got := inspect("doc", source, "textDocument/definition", position{4, 6}).(object)["range"].(span).Start; got != (position{1, 8}) {
		t.Fatal(got)
	}
	for _, input := range []string{"fn", "fn foo[", "var (", "closure x[[]int x] (", "print .", "/*", "var [x,", "print “hi"} {
		inspect("doc", input, "textDocument/documentSymbol", position{})
	}
	diag := check("doc", `print "🚀"; print absent;`)
	if len(diag) != 1 || diag[0]["range"].(span).Start.Character != 18 {
		t.Fatal(diag)
	}
}
