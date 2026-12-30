package main

import (
	"bufio"
	"flag"
	"log"
	"net"
	"os"

	"github.com/abdooman21/sockts/chat"
	httputils "github.com/abdooman21/sockts/utils"
	"github.com/abdooman21/sockts/wsutils"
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
		go handleConn(chat.NewTracedConn(conn, *trace))
	}
}

func handleConn(conn net.Conn) {
	defer conn.Close()

	br := bufio.NewReader(conn)
	req, err := httputils.ReadRequest(br)
	if err != nil {
		httputils.WriteHttpError(conn, "400 Bad Request", nil)
		log.Printf("error on req , %s\n", err)
		return
	}
	switch {
	case httputils.HeaderHasToken(req.Headers.Get("Upgrade"), "websocket"):
		if err := httputils.ServerHandshake(conn, req); err != nil {
			log.Printf("handshake failed (%s): %v\n", conn.RemoteAddr(), err)
			return
		}
		wsConn := &httputils.BufferedConn{Conn: conn, Br: br}
		wsutils.WsSession(wsConn)
	case httputils.HeaderHasToken(req.Headers.Get("Upgrade"), "chat"):
		wsConn := &httputils.BufferedConn{Conn: conn, Br: br}
		chat.ChatSession(wsConn)
	default:
		httputils.WriteHttpError(conn, "501 Not Implemented", nil)
		return
	}
}
