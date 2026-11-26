package chat

import (
	"encoding/hex"
	"log"
	"net"
	"os"
	"sync"
)

type TracedConn struct {
	net.Conn
	l  log.Logger
	mu sync.Mutex
}

func NewTracedConn(conn net.Conn, activate bool) net.Conn {
	if !activate {
		return conn
	}
	return &TracedConn{
		Conn: conn,
		l:    *log.New(os.Stdout, "[TRACE] ", log.Lmicroseconds)}

}

func (c *TracedConn) Write(b []byte) (int, error) {
	n, err := c.Conn.Write(b)
	c.mu.Lock()
	c.l.Printf("WRITE bytes=%d err=%v\n%s", n, err, hex.Dump(b[:n]))
	c.mu.Unlock()
	return n, err
}
func (c *TracedConn) Read(b []byte) (int, error) {
	n, err := c.Conn.Read(b)
	c.mu.Lock()
	c.l.Printf("READ bytes=%d err=%v\n%s", n, err, hex.Dump(b[:n]))
	c.mu.Unlock()
	return n, err
}
