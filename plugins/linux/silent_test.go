package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// Ein Gerät, das die Verbindung annimmt und dann schweigt, hält niemanden auf: weder über die Frist
// hinaus noch, wenn der Auftrag vorher endet.
func TestSilentServer(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			defer c.Close()
		}
	}()
	defer func(d time.Duration) { handshakeTimeout = d }(handshakeTimeout)
	port := ln.Addr().(*net.TCPAddr).Port
	scan := func(ctx context.Context) time.Duration {
		t.Helper()
		begin := time.Now()
		done := make(chan error, 1)
		go func() { _, _, err := scanHostKey(ctx, "127.0.0.1", port); done <- err }()
		select {
		case err := <-done:
			if err != errConnect {
				t.Fatalf("error %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("still waiting for a silent server")
		}
		return time.Since(begin)
	}
	handshakeTimeout = 200 * time.Millisecond
	scan(context.Background())
	handshakeTimeout = time.Minute
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	scan(ctx)
}

// Dasselbe, wenn es erst nach der Anmeldung verstummt: der Befehl endet mit seiner Frist.
func TestSilentAfterLogin(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(key)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		cfg := &ssh.ServerConfig{NoClientAuth: true}
		cfg.AddHostKey(signer)
		ssh.NewServerConn(c, cfg) // Kanäle nimmt niemand an
	}()
	c, err := ssh.Dial("tcp", ln.Addr().String(), &ssh.ClientConfig{User: "a", HostKeyCallback: ssh.InsecureIgnoreHostKey()})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- runSplit(ctx, c, "true", "", io.Discard, io.Discard) }()
	select {
	case err := <-done:
		if err == nil || errors.Is(err, errNoSudo) {
			t.Fatalf("error %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("still waiting")
	}
}
