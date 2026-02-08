package httpparser

// Span represents a range [Start, End) into the input buffer.
type Span struct {
	Start int
	End   int
}

// Header is a single HTTP header as offset pairs into the input buffer.
type Header struct {
	Name  Span
	Value Span
}

// MaxHeaders is the fixed upper bound on headers per request.
const MaxHeaders = 64

// Parser states.
const (
	stateMethodStart = iota
	stateMethod
	stateURIStart
	stateURI
	stateVersionStart
	stateVersion
	stateRequestLineEnd
	stateHeaderFieldStart
	stateHeaderField
	stateHeaderColon
	stateHeaderValueStart
	stateHeaderValue
	stateHeaderLineEnd
	stateHeadersComplete
	stateBody
	stateDone
	stateError
)

// Common errors.
var (
	ErrInvalidMethod    = parserError("invalid method")
	ErrInvalidURI       = parserError("invalid URI")
	ErrInvalidVersion   = parserError("invalid HTTP version")
	ErrInvalidHeader    = parserError("invalid header")
	ErrTooManyHeaders   = parserError("too many headers")
	ErrIncompleteParse  = parserError("incomplete input")
	ErrInvalidCharacter = parserError("invalid character")
)

type parserError string

func (e parserError) Error() string { return string(e) }

// Parser is an HTTP/1.x request parser.
type Parser struct {
	state int
	pos   int

	buf []byte

	// Request line
	method  Span
	uri     Span
	version Span

	headers  [MaxHeaders]Header
	nHeaders int

	// Body
	contentLength int
	chunked       bool
	bodyStart     int
}

func (p *Parser) Reset() {
	p.state = stateMethodStart
	p.pos = 0
	p.buf = nil
	p.method = Span{}
	p.uri = Span{}
	p.version = Span{}
	p.nHeaders = 0
	p.contentLength = -1
	p.chunked = false
	p.bodyStart = 0
}

// Parse parses the HTTP request in buf.
// If the input is incomplete, returns (0, nil).
func (p *Parser) Parse(buf []byte) (int, error) {
	p.buf = buf
	n := len(buf)

	for p.pos < n {
		c := buf[p.pos]

		switch p.state {
		case stateMethodStart:
			if !isTokenChar(c) {
				return p.pos, ErrInvalidMethod
			}
			p.method.Start = p.pos
			p.state = stateMethod

		case stateMethod:
			if c == ' ' {
				p.method.End = p.pos
				p.state = stateURIStart
				p.pos++
				continue
			}

		case stateURIStart:
			if c == ' ' {
				return p.pos, ErrInvalidURI
			}
			p.uri.Start = p.pos
			p.state = stateURI

		case stateURI:
			if c == ' ' {
				p.uri.End = p.pos
				p.state = stateVersionStart
				p.pos++
				continue
			}

		case stateVersionStart:
			if c != 'H' {
				return p.pos, ErrInvalidVersion
			}
			p.version.Start = p.pos
			p.state = stateVersion

		case stateVersion:
			if c == '\r' {
				p.version.End = p.pos
				p.state = stateRequestLineEnd
				p.pos++
				continue
			}

		case stateRequestLineEnd:
			if c != '\n' {
				return p.pos, ErrInvalidCharacter
			}
			p.state = stateHeaderFieldStart
			p.pos++
			continue

		case stateHeaderFieldStart:
			if c == '\r' {
				// End of headers section.
				p.state = stateHeadersComplete
				p.pos++
				continue
			}
			if !isTokenChar(c) {
				return p.pos, ErrInvalidHeader
			}
			if p.nHeaders >= MaxHeaders {
				return p.pos, ErrTooManyHeaders
			}
			p.headers[p.nHeaders].Name.Start = p.pos
			p.state = stateHeaderField

		case stateHeaderField:
			if c == ':' {
				p.headers[p.nHeaders].Name.End = p.pos
				p.state = stateHeaderColon
				p.pos++
				continue
			}
			if !isTokenChar(c) {
				return p.pos, ErrInvalidHeader
			}

		case stateHeaderColon:
			// Skip optional whitespace (OWS) after colon.
			if c == ' ' || c == '\t' {
				p.pos++
				continue
			}
			p.headers[p.nHeaders].Value.Start = p.pos
			p.state = stateHeaderValue

		case stateHeaderValue:
			if c == '\r' {
				p.headers[p.nHeaders].Value.End = p.pos
				p.detectSpecialHeader(p.nHeaders)
				p.nHeaders++
				p.state = stateHeaderLineEnd
				p.pos++
				continue
			}

		case stateHeaderLineEnd:
			if c != '\n' {
				return p.pos, ErrInvalidCharacter
			}
			p.state = stateHeaderFieldStart
			p.pos++
			continue

		case stateHeadersComplete:
			if c != '\n' {
				return p.pos, ErrInvalidCharacter
			}
			p.bodyStart = p.pos + 1
			if p.contentLength == 0 || p.contentLength == -1 {
				// No body or unknown (treat as no body for requests).
				p.state = stateDone
				p.pos++
				return p.pos, nil
			}
			p.state = stateBody
			p.pos++
			continue

		case stateBody:
			remaining := n - p.pos
			if p.contentLength > 0 {
				bodyRead := p.pos - p.bodyStart
				need := p.contentLength - bodyRead
				if remaining >= need {
					p.pos += need
					p.state = stateDone
					return p.pos, nil
				}
				return 0, nil
			}
			p.state = stateDone
			p.pos = n
			return p.pos, nil

		case stateDone:
			return p.pos, nil

		case stateError:
			return p.pos, ErrInvalidCharacter
		}

		p.pos++
	}

	if p.state == stateDone {
		return p.pos, nil
	}

	return 0, nil
}

func (p *Parser) detectSpecialHeader(i int) {
	name := p.buf[p.headers[i].Name.Start:p.headers[i].Name.End]
	value := p.buf[p.headers[i].Value.Start:p.headers[i].Value.End]

	if len(name) == 14 && equalCaseInsensitive(name, contentLengthName) {
		p.contentLength = parseUint(value)
	} else if len(name) == 17 && equalCaseInsensitive(name, transferEncodingName) {
		if containsCaseInsensitive(value, chunkedValue) {
			p.chunked = true
		}
	}
}

const (
	contentLengthName    = "content-length"
	transferEncodingName = "transfer-encoding"
	chunkedValue         = "chunked"
)

func equalCaseInsensitive(s []byte, target string) bool {
	if len(s) != len(target) {
		return false
	}
	for i := 0; i < len(target); i++ {
		if toLower(s[i]) != target[i] {
			return false
		}
	}
	return true
}

func containsCaseInsensitive(haystack []byte, needle string) bool {
	nl := len(needle)
	if len(haystack) < nl {
		return false
	}
	for i := 0; i <= len(haystack)-nl; i++ {
		match := true
		for j := 0; j < nl; j++ {
			if toLower(haystack[i+j]) != needle[j] {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}

func toLower(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + ('a' - 'A')
	}
	return c
}

func parseUint(s []byte) int {
	if len(s) == 0 {
		return -1
	}
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return -1
		}
		n = n*10 + int(c-'0')
	}
	return n
}

// isTokenChar reports whether c is a valid HTTP token character (RFC 7230).
func isTokenChar(c byte) bool {
	// token = 1*tchar
	// tchar = "!" / "#" / "$" / "%" / "&" / "'" / "*" / "+" / "-" / "." /
	//         "^" / "_" / "`" / "|" / "~" / DIGIT / ALPHA
	if c >= 'A' && c <= 'Z' {
		return true
	}
	if c >= 'a' && c <= 'z' {
		return true
	}
	if c >= '0' && c <= '9' {
		return true
	}
	switch c {
	case '!', '#', '$', '%', '&', '\'', '*', '+', '-', '.', '^', '_', '`', '|', '~':
		return true
	}
	return false
}

func (p *Parser) Method() []byte {
	return p.buf[p.method.Start:p.method.End]
}

func (p *Parser) URI() []byte {
	return p.buf[p.uri.Start:p.uri.End]
}

func (p *Parser) Version() []byte {
	return p.buf[p.version.Start:p.version.End]
}

func (p *Parser) HeaderCount() int {
	return p.nHeaders
}

func (p *Parser) HeaderAt(i int) (name, value []byte) {
	h := p.headers[i]
	return p.buf[h.Name.Start:h.Name.End], p.buf[h.Value.Start:h.Value.End]
}

func (p *Parser) ContentLength() int {
	return p.contentLength
}

func (p *Parser) IsChunked() bool {
	return p.chunked
}

func (p *Parser) Body() []byte {
	if p.bodyStart == 0 || p.bodyStart >= len(p.buf) {
		return nil
	}
	return p.buf[p.bodyStart:]
}

func (p *Parser) Complete() bool {
	return p.state == stateDone
}
