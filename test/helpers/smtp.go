package helpers

import (
	"bufio"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// SMTPMessage is one message accepted by an SMTPServer.
type SMTPMessage struct {
	From string
	To   []string
	// Data is the raw message as received, headers and body.
	Data string
}

// SMTPServer is a minimal SMTP listener on loopback that accepts every
// message and records it. SMTP is an external protocol the daemon only speaks
// to, so a recording server is the way to observe a real delivery.
type SMTPServer struct {
	Host string
	Port int

	mu       sync.Mutex
	messages []SMTPMessage
}

// StartSMTP starts the listener and stops it when the test ends. It
// advertises no extensions, so the daemon's mail client sends in clear text
// without authentication.
func StartSMTP(t *testing.T) *SMTPServer {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen for smtp: %v", err)
	}
	host, portStr, _ := net.SplitHostPort(ln.Addr().String())
	port, _ := strconv.Atoi(portStr)
	s := &SMTPServer{Host: host, Port: port}

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go s.serve(conn)
		}
	}()
	t.Cleanup(func() { ln.Close() })
	return s
}

// Messages returns a copy of what the server has accepted so far.
func (s *SMTPServer) Messages() []SMTPMessage {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]SMTPMessage(nil), s.messages...)
}

func (s *SMTPServer) serve(conn net.Conn) {
	defer conn.Close()
	r := bufio.NewReader(conn)
	reply := func(format string, args ...any) { fmt.Fprintf(conn, format+"\r\n", args...) }

	reply("220 fake-smtp ready")
	var current SMTPMessage
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		upper := strings.ToUpper(line)
		switch {
		case strings.HasPrefix(upper, "EHLO"), strings.HasPrefix(upper, "HELO"):
			reply("250 fake-smtp")
		case strings.HasPrefix(upper, "MAIL FROM:"):
			current = SMTPMessage{From: addressOf(line)}
			reply("250 ok")
		case strings.HasPrefix(upper, "RCPT TO:"):
			current.To = append(current.To, addressOf(line))
			reply("250 ok")
		case upper == "DATA":
			reply("354 end data with <CR><LF>.<CR><LF>")
			var data strings.Builder
			for {
				l, err := r.ReadString('\n')
				if err != nil {
					return
				}
				if strings.TrimRight(l, "\r\n") == "." {
					break
				}
				data.WriteString(l)
			}
			current.Data = data.String()
			s.mu.Lock()
			s.messages = append(s.messages, current)
			s.mu.Unlock()
			reply("250 queued")
		case upper == "RSET", upper == "NOOP":
			reply("250 ok")
		case upper == "QUIT":
			reply("221 bye")
			return
		default:
			reply("502 command not implemented")
		}
	}
}

func addressOf(line string) string {
	start := strings.Index(line, "<")
	end := strings.Index(line, ">")
	if start < 0 || end < start {
		return ""
	}
	return line[start+1 : end]
}
