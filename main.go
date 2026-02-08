package main

import (
	"fmt"

	httpparser "http-parser/parser"
)

func main() {
	var p httpparser.Parser

	// --- Case 1: Simple GET ---
	fmt.Println("=== Case 1: Simple GET ===")
	p.Reset()
	req1 := []byte("GET /index.html HTTP/1.1\r\nHost: example.com\r\nAccept: text/html\r\n\r\n")
	n, err := p.Parse(req1)
	printResult(&p, n, err)

	// --- Case 2: POST with body ---
	fmt.Println("=== Case 2: POST with JSON body ===")
	p.Reset()
	req2 := []byte("POST /api/users HTTP/1.1\r\nContent-Type: application/json\r\nContent-Length: 23\r\n\r\n{\"name\":\"alice\",\"age\":30}")
	n, err = p.Parse(req2)
	printResult(&p, n, err)

	// --- Case 3: Many headers ---
	fmt.Println("=== Case 3: Many headers ===")
	p.Reset()
	req3 := []byte("DELETE /resource/42 HTTP/1.1\r\n" +
		"Host: api.example.com\r\n" +
		"Authorization: Bearer tok123\r\n" +
		"X-Request-ID: abc-def\r\n" +
		"Accept: */*\r\n" +
		"\r\n")
	n, err = p.Parse(req3)
	printResult(&p, n, err)

	// --- Case 4: Transfer-Encoding chunked ---
	fmt.Println("=== Case 4: Chunked transfer ===")
	p.Reset()
	req4 := []byte("PUT /upload HTTP/1.1\r\nTransfer-Encoding: chunked\r\n\r\n")
	n, err = p.Parse(req4)
	printResult(&p, n, err)

	// --- Case 5: Incomplete request ---
	fmt.Println("=== Case 5: Incomplete request ===")
	p.Reset()
	req5 := []byte("GET /partial HTTP/1.1\r\nHost: example.com\r\n")
	n, err = p.Parse(req5)
	printResult(&p, n, err)
}

func printResult(p *httpparser.Parser, n int, err error) {
	if err != nil {
		fmt.Printf("  Error: %v\n\n", err)
		return
	}
	if !p.Complete() {
		fmt.Printf("  Incomplete (consumed %d bytes so far)\n\n", n)
		return
	}

	fmt.Printf("  Method:         %s\n", p.Method())
	fmt.Printf("  URI:            %s\n", p.URI())
	fmt.Printf("  Version:        %s\n", p.Version())
	fmt.Printf("  Headers (%d):\n", p.HeaderCount())
	for i := 0; i < p.HeaderCount(); i++ {
		name, value := p.HeaderAt(i)
		fmt.Printf("    %s: %s\n", name, value)
	}
	if p.ContentLength() >= 0 {
		fmt.Printf("  Content-Length: %d\n", p.ContentLength())
	}
	if p.IsChunked() {
		fmt.Printf("  Chunked:        true\n")
	}
	if body := p.Body(); body != nil {
		fmt.Printf("  Body:           %s\n", body)
	}
	fmt.Printf("  Bytes consumed: %d\n\n", n)
}
