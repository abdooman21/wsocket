package httputils

import (
	"bufio"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

const MaxHeaderBytes = 8 * 1024

var (
	ErrHeaderTooLarge = errors.New("http: header block exceeds 8192 bytes")
	ErrBareLF         = errors.New("http: bare LF line ending rejected (CRLF required)")
	ErrBareCR         = errors.New("http: bare CR inside line rejected")
	ErrMalformedLine  = errors.New("http: malformed request or status line")
	ErrMalformedHdr   = errors.New("http: malformed header field")
)

type Headers map[string]string

func (h Headers) Set(name, value string) {
	h[strings.ToLower(name)] = value
}

func (h Headers) Add(name, value string) {
	key := strings.ToLower(name)
	if existing, ok := h[key]; ok && existing != "" {
		h[key] = existing + ", " + value
		return
	}
	h[key] = value
}

func (h Headers) Get(name string) string {
	return h[strings.ToLower(name)]
}

func (h Headers) Lookup(name string) (string, bool) {
	v, ok := h[strings.ToLower(name)]
	return v, ok
}

type Request struct {
	Method  string
	Target  string
	Version string
	Headers Headers
}
type Response struct {
	Version string
	Status  int
	Reason  string
	Headers Headers
}

func ReadRequest(br *bufio.Reader) (*Request, error) {
	totalBytes := 0

	reqLine, n, err := readCRLFLine(br, MaxHeaderBytes-totalBytes)
	totalBytes += n
	if err != nil {
		return nil, err
	}

	parts := strings.Split(reqLine, " ")
	if len(parts) != 3 || !isValidToken(parts[0]) || parts[1] == "" || !isValidHTTPVersion(parts[2]) {
		return nil, fmt.Errorf("%w: %q", ErrMalformedLine, reqLine)
	}

	hdrs, _, err := readHeaders(br, MaxHeaderBytes-totalBytes)
	if err != nil {
		return nil, err
	}

	return &Request{
		Method:  parts[0],
		Target:  parts[1],
		Version: parts[2],
		Headers: hdrs,
	}, nil
}

func ReadResponse(br *bufio.Reader) (*Response, error) {
	totalBytes := 0

	statusLine, n, err := readCRLFLine(br, MaxHeaderBytes-totalBytes)
	totalBytes += n
	if err != nil {
		return nil, err
	}

	ver, rest, ok := strings.Cut(statusLine, " ")
	if !ok || !isValidHTTPVersion(ver) {
		return nil, fmt.Errorf("%w: %q", ErrMalformedLine, statusLine)
	}
	codeStr, reason, ok := strings.Cut(rest, " ")
	if !ok || len(codeStr) != 3 {
		return nil, fmt.Errorf("%w: %q", ErrMalformedLine, statusLine)
	}
	code, err := strconv.Atoi(codeStr)
	if err != nil || code < 100 || code > 599 {
		return nil, fmt.Errorf("%w: invalid status code %q", ErrMalformedLine, codeStr)
	}

	hdrs, _, err := readHeaders(br, MaxHeaderBytes-totalBytes)
	if err != nil {
		return nil, err
	}

	return &Response{
		Version: ver,
		Status:  code,
		Reason:  reason,
		Headers: hdrs,
	}, nil
}

func readHeaders(br *bufio.Reader, remaining int) (Headers, int, error) {
	hdrs := make(Headers)
	consumed := 0

	for {
		line, n, err := readCRLFLine(br, remaining-consumed)
		consumed += n
		if err != nil {
			return nil, consumed, err
		}
		if line == "" {
			return hdrs, consumed, nil
		}
		// (RFC 9112 5.2).
		if line[0] == ' ' || line[0] == '\t' {
			return nil, consumed, fmt.Errorf("%w: obs-fold rejected", ErrMalformedHdr)
		}

		name, val, found := strings.Cut(line, ":")
		if !found || !isValidToken(name) {
			return nil, consumed, fmt.Errorf("%w: %q", ErrMalformedHdr, line)
		}

		hdrs.Add(name, strings.Trim(val, " \t"))
	}
}

func readCRLFLine(br *bufio.Reader, remaining int) (string, int, error) {
	var buf []byte
	bytesRead := 0

	for {
		chunk, err := br.ReadSlice('\n')
		bytesRead += len(chunk)
		if bytesRead > remaining {
			return "", bytesRead, ErrHeaderTooLarge
		}
		buf = append(buf, chunk...)

		if err == nil {
			break
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		return "", bytesRead, err
	}

	if len(buf) < 2 || buf[len(buf)-2] != '\r' {
		return "", bytesRead, ErrBareLF
	}

	line := string(buf[:len(buf)-2])
	if strings.IndexByte(line, '\r') != -1 {
		return "", bytesRead, ErrBareCR
	}
	return line, bytesRead, nil
}

func isValidHTTPVersion(v string) bool {
	if !strings.HasPrefix(v, "HTTP/") || len(v) != 8 || v[6] != '.' {
		return false
	}
	return v[5] >= '0' && v[5] <= '9' && v[7] >= '0' && v[7] <= '9'
}

func isValidToken(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		// RFC 9110 §5.6.2 tchar: visible ASCII except delimiters
		if c <= 0x20 || c >= 0x7f || strings.IndexByte("()<>@,;:\\\"/[]?={}", c) != -1 {
			return false
		}
	}
	return true
}
