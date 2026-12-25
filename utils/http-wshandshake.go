package httputils

import (
	"bufio"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"net"
	"strconv"
	"strings"
)

const websocketGUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

type BufferedConn struct {
	net.Conn
	Br *bufio.Reader
}

func (bc *BufferedConn) Read(p []byte) (int, error) {
	return bc.Br.Read(p)
}

func ComputeAccept(key string) string {
	sum := sha1.Sum([]byte(strings.TrimSpace(key) + websocketGUID))
	return base64.StdEncoding.EncodeToString(sum[:])
}

func ClientWebsocketHandshake(conn net.Conn, host, path string) (net.Conn, error) {

	var nonce [16]byte

	rand.Read(nonce[:])
	key := base64.StdEncoding.EncodeToString(nonce[:])

	req := "GET " + path + " HTTP/1.1\r\n" +
		"Host: " + host + "\r\n" +
		"Upgrade: websocket\r\n" +
		"Connection: Upgrade\r\n" +
		"Sec-WebSocket-Key: " + key + "\r\n" +
		"Sec-WebSocket-Version: 13\r\n" +
		"\r\n"

	if _, err := conn.Write([]byte(req)); err != nil {
		return nil, fmt.Errorf("write upgrade request: %w", err)
	}
	br := bufio.NewReader(conn)
	res, err := ReadResponse(br)
	if err != nil {
		return nil, fmt.Errorf("reading response err: %w", err)
	}
	if res.Status != 101 {
		return nil, fmt.Errorf("unexpected HTTP status %d %s (version=%q)",
			res.Status, res.Reason, res.Headers.Get("Sec-WebSocket-Version"))
	}
	if !HeaderHasToken(res.Headers.Get("Upgrade"), "websocket") {
		return nil, fmt.Errorf("invalid response Upgrade header %q", res.Headers.Get("Upgrade"))
	}
	if !HeaderHasToken(res.Headers.Get("Connection"), "upgrade") {
		return nil, fmt.Errorf("invalid response Connection header %q", res.Headers.Get("Connection"))
	}

	// response cleared up, now i check for WS key
	expected := ComputeAccept(key)
	got := strings.TrimSpace(res.Headers.Get("Sec-WebSocket-Accept"))
	if subtle.ConstantTimeCompare([]byte(expected), []byte(got)) != 1 {
		return nil, fmt.Errorf("Sec-WebSocket-Accept mismatch: got %q, want %q", got, expected)
	}

	return &BufferedConn{Conn: conn, Br: br}, nil
}

// ServerHandshake validates all RFC 6455 client opening handshake rules
// and writes either 101 Switching Protocols or 400 Bad Request.
// #1: GET method and HTTP/1.1 or higher
// #6 & §4.4: Sec-WebSocket-Version must be 13; reply 400 + Sec-WebSocket-Version: 13 on mismatch
// #2: Host header is required
// #3: Upgrade header must contain "websocket" token (case-insensitive)
// #4: Connection header must contain "Upgrade" token (case-insensitive)
// #5: Sec-WebSocket-Key must decode from base64 to a 16-byte nonce
// Send 101 Switching Protocols response
func ServerHandshake(conn net.Conn, req *Request) error {
	// #1: GET method and HTTP/1.1 or higher
	if req.Method != "GET" {
		WriteHttpError(conn, "400 Bad Request", nil)
		return fmt.Errorf("unsupported method %q: want GET", req.Method)
	}
	if !httpVersionAtLeast11(req.Version) {
		WriteHttpError(conn, "400 Bad Request", nil)
		return fmt.Errorf("unsupported version %q", req.Version)
	}

	// #2: Host header is required
	if strings.TrimSpace(req.Headers.Get("Host")) == "" {
		WriteHttpError(conn, "400 Bad Request", nil)
		return fmt.Errorf("missing Host header")
	}

	// #3: Upgrade header must contain "websocket" token (case-insensitive)
	if !HeaderHasToken(req.Headers.Get("Upgrade"), "websocket") {
		WriteHttpError(conn, "400 Bad Request", nil)
		return fmt.Errorf("invalid Upgrade header %q", req.Headers.Get("Upgrade"))
	}

	// #4: Connection header must contain "Upgrade" token (case-insensitive)
	if !HeaderHasToken(req.Headers.Get("Connection"), "upgrade") {
		WriteHttpError(conn, "400 Bad Request", nil)
		return fmt.Errorf("invalid Connection header %q", req.Headers.Get("Connection"))
	}

	// #6 & §4.4: Sec-WebSocket-Version must be 13; reply 400 + Sec-WebSocket-Version: 13 on mismatch
	if strings.TrimSpace(req.Headers.Get("Sec-WebSocket-Version")) != "13" {
		WriteHttpError(conn, "400 Bad Request", map[string]string{
			"Sec-WebSocket-Version": "13",
		})
		return fmt.Errorf("unsupported Sec-WebSocket-Version %q", req.Headers.Get("Sec-WebSocket-Version"))
	}

	// #5: Sec-WebSocket-Key must decode from base64 to a 16-byte nonce
	key := strings.TrimSpace(req.Headers.Get("Sec-WebSocket-Key"))
	decodedKey, err := base64.StdEncoding.Strict().DecodeString(key)
	if err != nil || len(decodedKey) != 16 {
		WriteHttpError(conn, "400 Bad Request", nil)
		return fmt.Errorf("invalid websocket key %q", req.Headers.Get("Sec-WebSocket-Key"))
	}

	// Send 101 Switching Protocols
	accept := ComputeAccept(key)
	resp := "HTTP/1.1 101 Switching Protocols\r\n" +
		"Upgrade: websocket\r\n" +
		"Connection: Upgrade\r\n" +
		"Sec-WebSocket-Accept: " + accept + "\r\n" +
		"\r\n"

	if _, err := conn.Write([]byte(resp)); err != nil {
		return fmt.Errorf("write 101 response: %w", err)
	}

	return nil
}

func HeaderHasToken(header, token string) bool {
	tokens := strings.Split(header, ",")
	for _, head := range tokens {
		if strings.EqualFold(strings.TrimSpace(head), token) {
			return true
		}
	}
	return false
}

func httpVersionAtLeast11(v string) bool {

	major, err := strconv.Atoi(v[5:6])
	if err != nil {
		return false
	}
	minor, err := strconv.Atoi(v[7:8])
	if err != nil {
		return false
	}
	return major > 1 || (major == 1 && minor >= 1)
}
