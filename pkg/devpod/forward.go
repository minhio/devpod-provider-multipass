package devpod

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/crypto/ssh"
)

type portForward struct {
	local, remote uint16
}

func parseForwards(value string) ([]portForward, error) {
	if strings.TrimSpace(value) == "" {
		return nil, nil
	}
	var forwards []portForward
	used := make(map[uint16]bool)
	for _, item := range strings.Split(value, ",") {
		left, right, mapped := strings.Cut(strings.TrimSpace(item), ":")
		if !mapped {
			right = left
		}
		local, errLocal := strconv.ParseUint(left, 10, 16)
		remote, errRemote := strconv.ParseUint(right, 10, 16)
		if errLocal != nil || errRemote != nil || local == 0 || remote == 0 {
			return nil, fmt.Errorf("%s: invalid %q, expected LOCAL[:REMOTE] with ports from 1 to 65535", MULTIPASS_FORWARD_PORTS, item)
		}
		if used[uint16(local)] {
			return nil, fmt.Errorf("%s: duplicate local port %d", MULTIPASS_FORWARD_PORTS, local)
		}
		used[uint16(local)] = true
		forwards = append(forwards, portForward{uint16(local), uint16(remote)})
	}
	return forwards, nil
}

func loopback(port uint16) string {
	return net.JoinHostPort("127.0.0.1", strconv.Itoa(int(port)))
}

type dialFunc func(context.Context, string, string) (net.Conn, error)

func addressInUse(err error) bool {
	// Winsock returns WSAEADDRINUSE, distinct from Go's Windows EADDRINUSE.
	const wsaAddrInUse = syscall.Errno(10048)
	return errors.Is(err, syscall.EADDRINUSE) || (runtime.GOOS == "windows" && errors.Is(err, wsaAddrInUse))
}

// DevPod can open several overlapping tunnels. The listening socket selects
// the owner. Other sessions retry so they can take over when that tunnel ends.
func (f portForward) serve(ctx context.Context, dial dialFunc) {
	local, remote := loopback(f.local), loopback(f.remote)
	warned := false
	var listener net.Listener
	for {
		var err error
		listener, err = (&net.ListenConfig{}).Listen(ctx, "tcp4", local)
		if err == nil {
			break
		}
		if ctx.Err() != nil {
			return
		}
		if !addressInUse(err) {
			log.Printf("[forward] cannot listen on %s: %v", local, err)
			return
		}
		if !warned {
			log.Printf("[forward] %s occupied, retrying while connected", local)
			warned = true
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
	defer listener.Close()
	stop := context.AfterFunc(ctx, func() { listener.Close() })
	defer stop()
	var active sync.WaitGroup
	defer active.Wait()
	for {
		conn, err := listener.Accept()
		if err != nil {
			if ctx.Err() == nil {
				log.Printf("[forward] accept %s: %v", local, err)
			}
			return
		}
		active.Go(func() { forwardConnection(ctx, conn, remote, dial) })
	}
}

func forwardConnection(ctx context.Context, conn net.Conn, remote string, dial dialFunc) {
	defer conn.Close()
	closeLocal := context.AfterFunc(ctx, func() { conn.Close() })
	defer closeLocal()
	dialCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	target, err := dial(dialCtx, "tcp", remote)
	cancel()
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("[forward] %s to %s: %v", conn.LocalAddr(), remote, err)
		}
		return
	}
	defer target.Close()
	closeTarget := context.AfterFunc(ctx, func() { target.Close() })
	defer closeTarget()
	relay(conn, target)
}

// Propagate EOF independently so protocols can reply after a client FIN.
func relay(a, b net.Conn) {
	var copies sync.WaitGroup
	pump := func(dst, src net.Conn) {
		if _, err := io.Copy(dst, src); err == nil {
			if writer, ok := dst.(interface{ CloseWrite() error }); ok && writer.CloseWrite() == nil {
				return
			}
		}
		dst.Close()
		src.Close()
	}
	copies.Go(func() { pump(a, b) })
	pump(b, a)
	copies.Wait()
}

// Deleting a VM can leave its TCP connection half-open without a FIN or RST.
// Even a negative reply to this global request proves the peer is alive.
func monitorSSH(ctx context.Context, client *ssh.Client) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			timeout := time.AfterFunc(10*time.Second, func() { client.Close() })
			_, _, err := client.SendRequest("keepalive@openssh.com", true, nil)
			timeout.Stop()
			if err != nil {
				client.Close()
				return
			}
		}
	}
}
