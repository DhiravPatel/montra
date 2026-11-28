// Package clamdtest is a fake ClamAV daemon for tests. It speaks the real
// clamd TCP protocol (zINSTREAM / nINSTREAM with 4-byte big-endian chunk
// lengths and a zero-length terminator, zPING) and answers
// "stream: OK" or "stream: Eicar-Test-Signature FOUND" when the stream
// contains the EICAR test string, like clamd with the official signatures.
package clamdtest

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

// EICAR is the industry-standard anti-virus test string (harmless; every
// scanner reports it as Eicar-Test-Signature).
const EICAR = `X5O!P%@AP[4\PZX54(P^)7CC)7}$EICAR-STANDARD-ANTIVIRUS-TEST-FILE!$H+H*`

// Server is a fake clamd listening on 127.0.0.1.
type Server struct {
	Addr string
	// MaxStream mimics clamd's StreamMaxLength (0 = 25 MiB).
	MaxStream int

	mu    sync.Mutex
	ln    net.Listener
	scans int
	wg    sync.WaitGroup
}

// Start listens on a free local port; the server stops at test cleanup.
func Start(t testing.TB) *Server {
	t.Helper()
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{Addr: ln.Addr().String()}
	s.serve(ln)
	t.Cleanup(s.Stop)
	return s
}

// Stop closes the listener: new connections are refused.
func (s *Server) Stop() {
	s.mu.Lock()
	ln := s.ln
	s.ln = nil
	s.mu.Unlock()
	if ln != nil {
		_ = ln.Close()
	}
	s.wg.Wait()
}

// Restart listens again on the same address after Stop.
func (s *Server) Restart(t testing.TB) {
	t.Helper()
	var ln net.Listener
	var err error
	for i := 0; i < 50; i++ {
		if ln, err = (&net.ListenConfig{}).Listen(context.Background(), "tcp", s.Addr); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("restart fake clamd: %v", err)
	}
	s.serve(ln)
}

// Scans counts completed INSTREAM scans.
func (s *Server) Scans() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.scans
}

func (s *Server) serve(ln net.Listener) {
	s.mu.Lock()
	s.ln = ln
	s.mu.Unlock()
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			s.wg.Add(1)
			go func() {
				defer s.wg.Done()
				defer func() { _ = c.Close() }()
				_ = c.SetDeadline(time.Now().Add(30 * time.Second))
				s.handle(c)
			}()
		}
	}()
}

func (s *Server) handle(c net.Conn) {
	r := bufio.NewReader(c)
	// Commands are prefixed by z (NUL-terminated) or n (newline-terminated).
	prefix, err := r.ReadByte()
	if err != nil {
		return
	}
	term := byte(0)
	if prefix == 'n' {
		term = '\n'
	} else if prefix != 'z' {
		_, _ = io.WriteString(c, "UNKNOWN COMMAND\n")
		return
	}
	cmd, err := r.ReadString(term)
	if err != nil {
		return
	}
	reply := func(msg string) { _, _ = c.Write(append([]byte(msg), term)) }
	switch strings.TrimRight(cmd, "\x00\n") {
	case "PING":
		reply("PONG")
	case "INSTREAM":
		limit := s.MaxStream
		if limit <= 0 {
			limit = 25 << 20
		}
		var data bytes.Buffer
		var size [4]byte
		for {
			if _, err := io.ReadFull(r, size[:]); err != nil {
				return
			}
			n := int(binary.BigEndian.Uint32(size[:]))
			if n == 0 {
				break
			}
			if data.Len()+n > limit {
				reply("INSTREAM size limit exceeded. ERROR")
				return
			}
			if _, err := io.CopyN(&data, r, int64(n)); err != nil {
				return
			}
		}
		s.mu.Lock()
		s.scans++
		s.mu.Unlock()
		if bytes.Contains(data.Bytes(), []byte(EICAR)) {
			reply("stream: Eicar-Test-Signature FOUND")
			return
		}
		reply("stream: OK")
	default:
		reply("UNKNOWN COMMAND")
	}
}
