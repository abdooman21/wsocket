package httputils

import (
	"net"
	"strings"
)

func WriteHttpError(conn net.Conn, status string, extraHeaders map[string]string) {
	b := strings.Builder{}
	b.WriteString("HTTP/1.1 " + status + "\r\n")
	for k, v := range extraHeaders {
		b.WriteString(k + ": " + v + "\r\n")
	}
	b.WriteString("Content-Length: 0\r\n")
	b.WriteString("Connection: close\r\n\r\n")

	_, _ = conn.Write([]byte(b.String()))
}
