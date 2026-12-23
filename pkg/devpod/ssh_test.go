package devpod

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func TestMachineKeyReuse(t *testing.T) {
	folder := t.TempDir()
	public, err := machinePublicKey(folder)
	if err != nil {
		t.Fatal(err)
	}
	privatePath := filepath.Join(folder, "id_devpod_rsa")
	info, err := os.Stat(privatePath)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		t.Fatalf("private key is accessible to other users: %v", info.Mode())
	}

	signer, err := loadMachineKey(folder)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(public, ssh.MarshalAuthorizedKey(signer.PublicKey())) {
		t.Fatal("cloud-init key does not match the machine's private key")
	}
	if err := os.WriteFile(privatePath+".pub", []byte("stale public key"), 0644); err != nil {
		t.Fatal(err)
	}
	reused, err := machinePublicKey(folder)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(public, reused) {
		t.Fatal("existing machine identity changed")
	}
}

func TestInvalidMachineKeyIsPreserved(t *testing.T) {
	folder := t.TempDir()
	path := filepath.Join(folder, "id_devpod_rsa")
	if err := os.WriteFile(path, []byte("invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := machinePublicKey(folder); err == nil {
		t.Fatal("accepted an invalid private key")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "invalid" {
		t.Fatal("existing key was lost")
	}
}

func testSigner(t *testing.T) ssh.Signer {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return signer
}

func TestSSHHostVerification(t *testing.T) {
	client := testSigner(t)
	host := testSigner(t).PublicKey()
	config, err := sshConfig(client, ssh.MarshalAuthorizedKey(host))
	if err != nil {
		t.Fatal(err)
	}
	if err := config.HostKeyCallback("vm:22", nil, host); err != nil {
		t.Fatalf("rejected the instance host key: %v", err)
	}
	if err := config.HostKeyCallback("vm:22", nil, testSigner(t).PublicKey()); err == nil {
		t.Fatal("accepted a different instance host key")
	}
	if _, err := sshConfig(client, []byte("invalid")); err == nil {
		t.Fatal("accepted malformed host key data")
	}
}

func TestMachineIDFromEnv(t *testing.T) {
	for _, id := range []string{"", "--all", "-h"} {
		t.Setenv("MACHINE_ID", id)
		if _, err := machineIDFromEnv(); err == nil {
			t.Fatalf("accepted invalid machine ID %q", id)
		}
	}
	t.Setenv("MACHINE_ID", "devpod-test")
	if id, err := machineIDFromEnv(); err != nil || id != "devpod-test" {
		t.Fatalf("unexpected machine ID %q, error %v", id, err)
	}
}

func TestHandshakeTimeout(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	config, err := sshConfig(testSigner(t), ssh.MarshalAuthorizedKey(testSigner(t).PublicKey()))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 150*time.Millisecond)
	defer cancel()
	_, err = dialSSH(ctx, listener.Addr().String(), config)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("stalled handshake: %v", err)
	}
}
