package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"strings"

	"github.com/abdooman21/sockts/chat"
)

func main() {
	port := ":8090"
	ln, err := net.Listen("tcp", port)
	if err != nil {
		os.Exit(1)
	}
	defer ln.Close()
	trace := flag.Bool("trace", false, "log every Read/Write with byte count and hex dump")
	flag.Parse()

	log.Printf("on port %s\n", port)
	for {
		conn, err := ln.Accept()
		if err != nil {
			log.Println("failed ", err)
			continue
		}
		go chat.ChatSession(chat.NewTracedConn(conn, *trace))
	}
}

func handleConn(conn net.Conn) {
	defer conn.Close()

	br := bufio.NewReader(conn)
	for {
		line, err := br.ReadString('\n')

		if err != nil {
			if !errors.Is(err, io.EOF) {
				log.Println("read error:", err)
			}
			return
		}

		payload := strings.TrimRight(line, "\r\n")
		fmt.Fprintf(conn, "OK %d\n", len(payload))

	}
}

type Request struct {
	Method  string
	Path    string
	Version string
	Headers map[string]string
}

func ReadRequest(br *bufio.Reader) (*Request, error) {

	httpheader, err := br.ReadString('\n')
	if err != nil {
		return nil, err
	}
	request := Request{}
	splieted := strings.Fields(httpheader)

	if len(splieted) != 3 {
		return nil, errors.New("badRequest")
	}

	request.Method = strings.TrimSpace(splieted[0])
	request.Path = strings.TrimSpace(splieted[1])
	request.Version = strings.TrimSpace(splieted[2])
	request.Headers = make(map[string]string, 0)

	for {
		header, err := br.ReadString('\n')
		if err != nil {
			// if err == io.EOF {
			// 	break
			// }
			return &request, err
		}
		le := len(header)
		if (le < 2) || header[le-2] != '\r' {
			continue
		}
		bef, aft, found := strings.Cut(strings.TrimSpace(header), ":")
		if !found {
			if header == "\r\n" {
				break
			}
			continue
		}

		request.Headers[strings.ToLower(bef)] = aft

	}

	return &request, nil

}
