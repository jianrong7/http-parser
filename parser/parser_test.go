package httpparser

import (
	"bufio"
	"bytes"
	"net/http"
	"testing"
)

// ---------- Unit tests ----------

func TestParserReset(t *testing.T) {
	var p Parser
	p.Reset()

	if p.state != stateMethodStart {
		t.Fatalf("expected state %d, got %d", stateMethodStart, p.state)
	}
	if p.contentLength != -1 {
		t.Fatalf("expected contentLength -1, got %d", p.contentLength)
	}
}

func TestSimpleGet(t *testing.T) {
	var p Parser
	p.Reset()

	req := []byte("GET /index.html HTTP/1.1\r\nHost: example.com\r\nContent-Length: 0\r\n\r\n")
	n, err := p.Parse(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if n != len(req) {
		t.Fatalf("expected %d bytes consumed, got %d", len(req), n)
	}
	if !p.Complete() {
		t.Fatal("expected parser to be complete")
	}

	assertBytes(t, "method", p.Method(), []byte("GET"))
	assertBytes(t, "uri", p.URI(), []byte("/index.html"))
	assertBytes(t, "version", p.Version(), []byte("HTTP/1.1"))

	if p.HeaderCount() != 2 {
		t.Fatalf("expected 2 headers, got %d", p.HeaderCount())
	}
	assertHeader(t, &p, 0, "Host", "example.com")
	assertHeader(t, &p, 1, "Content-Length", "0")
	if p.ContentLength() != 0 {
		t.Fatalf("expected content-length 0, got %d", p.ContentLength())
	}
}

func TestPostWithBody(t *testing.T) {
	var p Parser
	p.Reset()

	req := []byte("POST /submit HTTP/1.1\r\nContent-Length: 13\r\n\r\nHello, World!")
	n, err := p.Parse(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if n != len(req) {
		t.Fatalf("expected %d bytes consumed, got %d", len(req), n)
	}
	if !p.Complete() {
		t.Fatal("expected parser to be complete")
	}

	assertBytes(t, "method", p.Method(), []byte("POST"))
	assertBytes(t, "uri", p.URI(), []byte("/submit"))
	assertBytes(t, "body", p.Body(), []byte("Hello, World!"))
	if p.ContentLength() != 13 {
		t.Fatalf("expected content-length 13, got %d", p.ContentLength())
	}
}

func TestMultipleHeaders(t *testing.T) {
	var p Parser
	p.Reset()

	req := []byte("GET / HTTP/1.1\r\n" +
		"Host: example.com\r\n" +
		"Accept: text/html\r\n" +
		"User-Agent: test/1.0\r\n" +
		"Connection: keep-alive\r\n" +
		"\r\n")
	n, err := p.Parse(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if n != len(req) {
		t.Fatalf("expected %d bytes consumed, got %d", len(req), n)
	}
	if p.HeaderCount() != 4 {
		t.Fatalf("expected 4 headers, got %d", p.HeaderCount())
	}
	assertHeader(t, &p, 0, "Host", "example.com")
	assertHeader(t, &p, 1, "Accept", "text/html")
	assertHeader(t, &p, 2, "User-Agent", "test/1.0")
	assertHeader(t, &p, 3, "Connection", "keep-alive")
}

func TestTransferEncodingChunked(t *testing.T) {
	var p Parser
	p.Reset()

	req := []byte("POST /data HTTP/1.1\r\nTransfer-Encoding: chunked\r\n\r\n")
	_, err := p.Parse(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !p.IsChunked() {
		t.Fatal("expected chunked to be true")
	}
}

func TestContentLengthCaseInsensitive(t *testing.T) {
	var p Parser
	p.Reset()

	req := []byte("GET / HTTP/1.1\r\nContent-LENGTH: 5\r\n\r\nHello")
	_, err := p.Parse(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if p.ContentLength() != 5 {
		t.Fatalf("expected content-length 5, got %d", p.ContentLength())
	}
	assertBytes(t, "body", p.Body(), []byte("Hello"))
}

func TestNoBody(t *testing.T) {
	var p Parser
	p.Reset()

	req := []byte("GET / HTTP/1.1\r\nHost: example.com\r\n\r\n")
	_, err := p.Parse(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !p.Complete() {
		t.Fatal("expected complete")
	}
	if p.Body() != nil {
		t.Fatalf("expected nil body, got %q", p.Body())
	}
}

func TestIncompleteRequest(t *testing.T) {
	var p Parser
	p.Reset()

	// Missing final \r\n
	req := []byte("GET / HTTP/1.1\r\nHost: example.com\r\n")
	n, err := p.Parse(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if n != 0 {
		t.Fatalf("expected 0 bytes consumed for incomplete, got %d", n)
	}
	if p.Complete() {
		t.Fatal("should not be complete")
	}
}

func TestIncompleteBody(t *testing.T) {
	var p Parser
	p.Reset()

	// Says 100 bytes but only provides 5
	req := []byte("POST / HTTP/1.1\r\nContent-Length: 100\r\n\r\nHello")
	n, err := p.Parse(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if n != 0 {
		t.Fatalf("expected 0 for incomplete body, got %d", n)
	}
}

func TestInvalidMethod(t *testing.T) {
	var p Parser
	p.Reset()

	req := []byte("\x00 / HTTP/1.1\r\n\r\n")
	_, err := p.Parse(req)
	if err != ErrInvalidMethod {
		t.Fatalf("expected ErrInvalidMethod, got %v", err)
	}
}

func TestParserReuse(t *testing.T) {
	var p Parser

	req1 := []byte("GET /first HTTP/1.1\r\nHost: a.com\r\n\r\n")
	p.Reset()
	_, err := p.Parse(req1)
	if err != nil {
		t.Fatalf("req1 error: %v", err)
	}
	assertBytes(t, "uri1", p.URI(), []byte("/first"))

	req2 := []byte("POST /second HTTP/1.1\r\nContent-Length: 2\r\n\r\nOK")
	p.Reset()
	_, err = p.Parse(req2)
	if err != nil {
		t.Fatalf("req2 error: %v", err)
	}
	assertBytes(t, "method2", p.Method(), []byte("POST"))
	assertBytes(t, "uri2", p.URI(), []byte("/second"))
	assertBytes(t, "body2", p.Body(), []byte("OK"))
}

func TestHeaderValueWithLeadingSpaces(t *testing.T) {
	var p Parser
	p.Reset()

	req := []byte("GET / HTTP/1.1\r\nHost:   example.com\r\n\r\n")
	_, err := p.Parse(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertHeader(t, &p, 0, "Host", "example.com")
}

func TestTooManyHeaders(t *testing.T) {
	var p Parser
	p.Reset()

	var buf []byte
	buf = append(buf, []byte("GET / HTTP/1.1\r\n")...)
	for i := 0; i < MaxHeaders+1; i++ {
		buf = append(buf, []byte("X-H: v\r\n")...)
	}
	buf = append(buf, []byte("\r\n")...)

	_, err := p.Parse(buf)
	if err != ErrTooManyHeaders {
		t.Fatalf("expected ErrTooManyHeaders, got %v", err)
	}
}

// ---------- Helpers ----------

func assertBytes(t *testing.T, label string, got, want []byte) {
	t.Helper()
	if !bytes.Equal(got, want) {
		t.Fatalf("%s: got %q, want %q", label, got, want)
	}
}

func assertHeader(t *testing.T, p *Parser, i int, wantName, wantValue string) {
	t.Helper()
	name, value := p.HeaderAt(i)
	if !bytes.Equal(name, []byte(wantName)) {
		t.Fatalf("header[%d] name: got %q, want %q", i, name, wantName)
	}
	if !bytes.Equal(value, []byte(wantValue)) {
		t.Fatalf("header[%d] value: got %q, want %q", i, value, wantValue)
	}
}

// ---------- Benchmarks ----------

func BenchmarkParseSimpleGet(b *testing.B) {
	var p Parser
	req := []byte("GET /index.html HTTP/1.1\r\nHost: example.com\r\nContent-Length: 0\r\n\r\n")

	b.ReportAllocs()
	b.SetBytes(int64(len(req)))

	for i := 0; i < b.N; i++ {
		p.Reset()
		p.Parse(req)
	}
}

func BenchmarkParsePostWithBody(b *testing.B) {
	var p Parser
	req := []byte("POST /api/data HTTP/1.1\r\nContent-Type: application/json\r\nContent-Length: 27\r\n\r\n{\"key\":\"value\",\"num\":42}")

	b.ReportAllocs()
	b.SetBytes(int64(len(req)))

	for i := 0; i < b.N; i++ {
		p.Reset()
		p.Parse(req)
	}
}

func BenchmarkParseManyHeaders(b *testing.B) {
	var p Parser
	req := []byte("GET / HTTP/1.1\r\n" +
		"Host: example.com\r\n" +
		"Accept: text/html\r\n" +
		"Accept-Encoding: gzip\r\n" +
		"Accept-Language: en-US\r\n" +
		"User-Agent: bench/1.0\r\n" +
		"Connection: keep-alive\r\n" +
		"Cache-Control: no-cache\r\n" +
		"Cookie: session=abc123\r\n" +
		"\r\n")

	b.ReportAllocs()
	b.SetBytes(int64(len(req)))

	for i := 0; i < b.N; i++ {
		p.Reset()
		p.Parse(req)
	}
}

// ---------- net/http comparison benchmarks ----------

func BenchmarkNetHTTPSimpleGet(b *testing.B) {
	raw := []byte("GET /index.html HTTP/1.1\r\nHost: example.com\r\nContent-Length: 0\r\n\r\n")

	b.ReportAllocs()
	b.SetBytes(int64(len(raw)))

	for i := 0; i < b.N; i++ {
		reader := bufio.NewReader(bytes.NewReader(raw))
		req, err := http.ReadRequest(reader)
		if err != nil {
			b.Fatal(err)
		}
		req.Body.Close()
	}
}

func BenchmarkNetHTTPPostWithBody(b *testing.B) {
	raw := []byte("POST /api/data HTTP/1.1\r\nContent-Type: application/json\r\nContent-Length: 27\r\n\r\n{\"key\":\"value\",\"num\":42}")

	b.ReportAllocs()
	b.SetBytes(int64(len(raw)))

	for i := 0; i < b.N; i++ {
		reader := bufio.NewReader(bytes.NewReader(raw))
		req, err := http.ReadRequest(reader)
		if err != nil {
			b.Fatal(err)
		}
		req.Body.Close()
	}
}

func BenchmarkNetHTTPManyHeaders(b *testing.B) {
	raw := []byte("GET / HTTP/1.1\r\n" +
		"Host: example.com\r\n" +
		"Accept: text/html\r\n" +
		"Accept-Encoding: gzip\r\n" +
		"Accept-Language: en-US\r\n" +
		"User-Agent: bench/1.0\r\n" +
		"Connection: keep-alive\r\n" +
		"Cache-Control: no-cache\r\n" +
		"Cookie: session=abc123\r\n" +
		"\r\n")

	b.ReportAllocs()
	b.SetBytes(int64(len(raw)))

	for i := 0; i < b.N; i++ {
		reader := bufio.NewReader(bytes.NewReader(raw))
		req, err := http.ReadRequest(reader)
		if err != nil {
			b.Fatal(err)
		}
		req.Body.Close()
	}
}
