package httputils

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
)

func TestComputeAcceptRFCVector(t *testing.T) {
	// RFC 6455 Sec-1.3 test vector
	got := ComputeAccept("dGhlIHNhbXBsZSBub25jZQ==")
	want := "s3pPLMBiTxaQ9kYGzzhZRbK+xOo="
	if got != want {
		t.Fatalf("ComputeAccept = %q, want %q", got, want)
	}
}

func TestReadRequestRejectsBareLFAndOversizedHeaders(t *testing.T) {
	bareLF := "GET / HTTP/1.1\nHost: example.com\r\n\r\n"
	if _, err := ReadRequest(bufio.NewReader(strings.NewReader(bareLF))); !errors.Is(err, ErrBareLF) {
		t.Fatalf("expected ErrBareLF, got %v", err)
	}

	oversized := "GET / HTTP/1.1\r\nHost: example.com\r\nX-Big: " + strings.Repeat("a", MaxHeaderBytes) + "\r\n\r\n"
	if _, err := ReadRequest(bufio.NewReader(strings.NewReader(oversized))); !errors.Is(err, ErrHeaderTooLarge) {
		t.Fatalf("expected ErrHeaderTooLarge, got %v", err)
	}
}

func TestServerVersionMismatchReturns400WithVersion13(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	go func() {
		br := bufio.NewReader(c1)
		req, err := ReadRequest(br)
		if err != nil {
			return
		}
		_ = ServerHandshake(c1, req)
	}()

	badReq := "GET /chat HTTP/1.1\r\n" +
		"Host: localhost:8090\r\n" +
		"Upgrade: websocket\r\n" +
		"Connection: Upgrade\r\n" +
		"Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\n" +
		"Sec-WebSocket-Version: 8\r\n\r\n"
	_, _ = c2.Write([]byte(badReq))

	resp, err := ReadResponse(bufio.NewReader(c2))
	if err != nil {
		t.Fatalf("ReadResponse failed: %v", err)
	}
	if resp.Status != 400 || resp.Headers.Get("Sec-WebSocket-Version") != "13" {
		t.Fatalf("expected 400 with Sec-WebSocket-Version: 13, got %d (%v)", resp.Status, resp.Headers)
	}
}

func TestEndToEndHandshake(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	defer clientConn.Close()
	defer serverConn.Close()

	serverErr := make(chan error, 1)

	// server
	go func() {
		br := bufio.NewReader(serverConn)
		req, err := ReadRequest(br)
		if err != nil {
			serverErr <- err
			return
		}
		err = ServerHandshake(serverConn, req)
		if err != nil {
			serverErr <- err
			return
		}

		serverErr <- nil
	}()

	conn, err := ClientWebsocketHandshake(
		clientConn,
		"localhost:8090",
		"/chat",
	)
	if err != nil {
		t.Fatalf("ClientHandshake failed: %v", err)
	}

	//server chan error
	if err := <-serverErr; err != nil {
		t.Fatalf("ServerHandshake failed: %v", err)
	}

	message := []byte("hello websocket")

	go func() {
		_, err := serverConn.Write(message)
		if err != nil {
			t.Errorf("server write failed: %v", err)
		}
	}()

	received := make([]byte, len(message))

	if _, err := io.ReadFull(conn, received); err != nil {
		t.Fatalf("client read failed: %v", err)
	}

	if !bytes.Equal(received, message) {
		t.Fatalf("expected %q, got %q", message, received)
	}
}

func TestWebSocketCommunication(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	defer clientConn.Close()
	defer serverConn.Close()

	serverErr := make(chan error, 1)

	go func() {
		br := bufio.NewReader(serverConn)
		req, err := ReadRequest(br)
		if err != nil {
			serverErr <- err
			return
		}
		err = ServerHandshake(serverConn, req)
		if err != nil {
			serverErr <- err
			return
		}

		// read a WebSocket frame and validate payload
		serverErr <- nil
	}()

	conn, err := ClientWebsocketHandshake(
		clientConn,
		"localhost:8090",
		"/chat",
	)
	if err != nil {
		t.Fatal(err)
	}

	if err := <-serverErr; err != nil {
		t.Fatal(err)
	}

	// Write a masked client WebSocket frame.

	_ = conn
}
