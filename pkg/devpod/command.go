package devpod

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"sync"
	"time"

	"github.com/minhio/devpod-provider-multipass/pkg/multipass"
	"golang.org/x/crypto/ssh"
)

// devpod uses this to inject itself into the environment and
// route all communication through the commands standard output and input.
func Command(ctx context.Context) error {
	log.Default().Printf("[devpod] command")

	// devpod sets the command to be executed as an env var
	// here we are retrieving the command to be executed
	devPodCommand := os.Getenv("COMMAND")
	if devPodCommand == "" {
		return errors.New("command environment variable is missing")
	}

	// get multipass options from env vars
	opts, err := OptsFromEnv()
	if err != nil {
		return err
	}

	forwards, err := parseForwards(os.Getenv(MULTIPASS_FORWARD_PORTS))
	if err != nil {
		return err
	}

	machineID, err := machineIDFromEnv()
	if err != nil {
		return err
	}
	folder, err := fromEnvOrError("MACHINE_FOLDER")
	if err != nil {
		return err
	}

	// init multipass client
	client, err := multipass.NewClient(opts.Path)
	if err != nil {
		return err
	}

	setup, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	client = client.WithQueryContext(setup)
	instance, err := client.GetInstance(machineID)
	if err != nil {
		return err
	}

	if len(instance.Ipv4) == 0 {
		return fmt.Errorf("instance %s has no IPv4 address", machineID)
	}

	signer, err := loadMachineKey(folder)
	if err != nil {
		return fmt.Errorf("load private key: %w", err)
	}

	// Ask Multipass for the instance's host key before trusting its IP address.
	hostKey, err := client.SSHHostKey(machineID)
	if err != nil {
		return fmt.Errorf("get instance SSH host key: %w", err)
	}
	config, err := sshConfig(signer, hostKey)
	if err != nil {
		return err
	}
	sshClient, err := dialSSH(setup, net.JoinHostPort(instance.Ipv4[0], "22"), config)
	if err != nil {
		return fmt.Errorf("create ssh client: %w", err)
	}
	defer sshClient.Close()
	stopSetup := context.AfterFunc(setup, func() { sshClient.Close() })
	defer stopSetup()

	session, err := sshClient.NewSession()
	if err != nil {
		return err
	}
	defer session.Close()
	session.Stdin, session.Stdout, session.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := session.Start(devPodCommand); err != nil {
		return err
	}
	if !stopSetup() {
		return setup.Err()
	}
	cancel()
	stopSession := context.AfterFunc(ctx, func() { sshClient.Close() })
	defer stopSession()
	forwardCtx, stopForwards := context.WithCancel(ctx)
	var listeners sync.WaitGroup
	if len(forwards) > 0 {
		listeners.Go(func() { monitorSSH(forwardCtx, sshClient) })
	}
	for _, forward := range forwards {
		listeners.Go(func() { forward.serve(forwardCtx, sshClient.DialContext) })
	}
	err = session.Wait()
	stopForwards()
	// Closing the transport releases pending direct-tcpip opens and blocked reads.
	sshClient.Close()
	listeners.Wait()
	return err
}

func sshConfig(signer ssh.Signer, hostKey []byte) (*ssh.ClientConfig, error) {
	key, _, _, _, err := ssh.ParseAuthorizedKey(hostKey)
	if err != nil {
		return nil, fmt.Errorf("parse instance SSH host key: %w", err)
	}
	return &ssh.ClientConfig{
		User:              "devpod",
		Auth:              []ssh.AuthMethod{ssh.PublicKeys(signer)},
		HostKeyCallback:   ssh.FixedHostKey(key),
		HostKeyAlgorithms: []string{ssh.KeyAlgoED25519},
	}, nil
}

// Bound both TCP connection and SSH handshake, without an idle deadline on IDE sessions.
func dialSSH(ctx context.Context, address string, config *ssh.ClientConfig) (*ssh.Client, error) {
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	transport, channels, requests, err := ssh.NewClientConn(conn, address, config)
	if err != nil {
		conn.Close()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}
	if !stop() {
		transport.Close()
		return nil, ctx.Err()
	}
	return ssh.NewClient(transport, channels, requests), nil
}
