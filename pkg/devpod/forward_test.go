package devpod

import (
	"context"
	"fmt"
	"io"
	"net"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestParseForwards(t *testing.T) {
	for _, input := range []string{"", "   "} {
		if rules, err := parseForwards(input); err != nil || len(rules) != 0 {
			t.Fatalf("forwarding enabled for %q", input)
		}
	}
	got, err := parseForwards("8080:80, 3000,15432:5432,1:65535,65535:80")
	want := []portForward{{8080, 80}, {3000, 3000}, {15432, 5432}, {1, 65535}, {65535, 80}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("parsed %v: %v", got, err)
	}
	for _, input := range []string{"0", "70000", "-1", "+22", "80:0", "80:65536", ":", "4:", "6:7:8", "localhost:80", "1,", "1,,2", "1,01:2", "1:2,1:3", "3.1", "8080/udp"} {
		if _, err := parseForwards(input); err == nil || !strings.Contains(err.Error(), MULTIPASS_FORWARD_PORTS) {
			t.Errorf("input %q: %v", input, err)
		}
	}
}

func TestForwardLifecycle(t *testing.T) {
	// Check the platform-specific bind error with a real occupied loopback port.
	occupied, err := net.Listen("tcp4", loopback(0))
	if err != nil {
		t.Fatal(err)
	}
	defer occupied.Close()
	if other, err := net.Listen("tcp4", occupied.Addr().String()); err == nil {
		other.Close()
		t.Fatal("duplicate bind succeeded")
	} else if !addressInUse(err) {
		t.Fatalf("unrecognized conflict: %v", err)
	}
	target, err := net.Listen("tcp4", loopback(0))
	if err != nil {
		t.Fatal(err)
	}
	defer target.Close()
	rule := portForward{uint16(occupied.Addr().(*net.TCPAddr).Port), uint16(target.Addr().(*net.TCPAddr).Port)}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		rule.serve(ctx, (&net.Dialer{}).DialContext)
	}()
	occupied.Close()
	deadline := time.Now().Add(5 * time.Second)
	var conn net.Conn
	for time.Now().Before(deadline) {
		conn, err = net.DialTimeout("tcp4", loopback(rule.local), time.Second)
		if err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	target.(*net.TCPListener).SetDeadline(deadline)
	peer, err := target.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	conn.SetDeadline(deadline)
	peer.SetDeadline(deadline)
	fmt.Fprint(conn, "request")
	conn.(*net.TCPConn).CloseWrite()
	if b, err := io.ReadAll(peer); err != nil || string(b) != "request" {
		t.Fatalf("request %q: %v", b, err)
	}
	fmt.Fprint(peer, "response")
	b := make([]byte, 8)
	if _, err := io.ReadFull(conn, b); err != nil || string(b) != "response" {
		t.Fatalf("response %q: %v", b, err)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("active forward did not stop")
	}
	if _, err := conn.Read(b); err == nil {
		t.Fatal("client still open")
	}
	if c, err := net.DialTimeout("tcp4", loopback(rule.local), time.Second); err == nil {
		c.Close()
		t.Fatal("listener survived cancellation")
	}
}
