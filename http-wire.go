package main

import "errors"

const maxHeaderBytes = 8 * 1024

var (
	ErrHeaderTooLarge = errors.New("http: header block exceeds 8192 bytes")
	ErrBareLF         = errors.New("http: bare LF line ending rejected (CRLF required)")
	ErrBareCR         = errors.New("http: bare CR inside line rejected")
	ErrMalformedLine  = errors.New("http: malformed request or status line")
	ErrMalformedHdr   = errors.New("http: malformed header field")
)
