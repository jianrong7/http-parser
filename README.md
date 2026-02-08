# http-parser

A zero-allocation, single-threaded HTTP/1.x request parser written in Go.

All parsing is done in-place using byte-slice offsets into the caller's buffer — no strings are copied, no memory is allocated on the heap.

## Benchmark Results

Compared against Go's `net/http.ReadRequest` on Apple M1 Pro:

| Benchmark              | http-parser | net/http    | Speedup         | Allocs  |
| ---------------------- | ----------- | ----------- | --------------- | ------- |
| Simple GET (2 headers) | 133 ns/op   | 1,377 ns/op | **~10x faster** | 0 vs 10 |
| POST + JSON body       | 161 ns/op   | 1,602 ns/op | **~10x faster** | 0 vs 13 |
| GET with 8 headers     | 374 ns/op   | 2,021 ns/op | **~5x faster**  | 0 vs 17 |

| Metric           | http-parser  | net/http         |
| ---------------- | ------------ | ---------------- |
| Heap allocations | **0 B/op**   | 5,177–5,345 B/op |
| Throughput       | 495–641 MB/s | 48–98 MB/s       |

## What's Missing

Compared to `net/http`, the following features are **not yet implemented**:

### Protocol

- **Chunked transfer decoding** — `Transfer-Encoding: chunked` is detected but the chunk framing (`<size>\r\n<data>\r\n...0\r\n\r\n`) is not decoded
- **HTTP response parsing** — only requests are supported
- **Bare LF tolerance** — `\n` without preceding `\r` is rejected; `net/http` accepts it
- **Header continuation lines (obs-fold)** — multi-line header values via leading whitespace are not handled
- **Trailer headers** — trailing headers after a chunked body are not parsed
- **Duplicate header merging** — multiple headers with the same name are stored separately, not merged into a comma-separated value

### URI / Routing

- **URL parsing** — the raw URI is returned as bytes; no decomposition into scheme, host, path, query, or fragment
- **Host header reconciliation** — absolute-form URIs (`GET http://example.com/path HTTP/1.1`) are not reconciled with the `Host` header

### Validation / Security

- **Request smuggling protections** — conflicting `Content-Length` and `Transfer-Encoding` headers, or duplicate `Content-Length` with differing values, are not rejected
- **Content-Length overflow** — very large values will silently overflow `int`
- **Max byte-size limits** — there is no cap on total header bytes (only a 64-header count limit)
- **HTTP version validation** — any bytes between `H` and `\r` are accepted as the version string

### Usability

- **Header lookup by name** — only index-based access (`HeaderAt(i)`) is provided
- **Body as `io.Reader`** — the body is returned as a raw `[]byte` sub-slice
- **Streaming / incremental I/O** — the full request must be present in a single buffer; there is no `bufio.Reader` integration

## Usage

```go
var p httpparser.Parser
p.Reset()

buf := []byte("GET /path HTTP/1.1\r\nHost: example.com\r\n\r\n")
n, err := p.Parse(buf)
if err != nil {
    // handle parse error
}
if p.Complete() {
    fmt.Printf("Method: %s\n", p.Method())
    fmt.Printf("URI:    %s\n", p.URI())
    for i := 0; i < p.HeaderCount(); i++ {
        name, value := p.HeaderAt(i)
        fmt.Printf("%s: %s\n", name, value)
    }
}
```

The parser is designed for reuse — call `p.Reset()` between requests. No `new()` or `make()` needed.
