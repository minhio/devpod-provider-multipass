package devpod

import (
	"errors"
	"fmt"
	"log"
	"os"

	"github.com/minhio/devpod-provider-multipass/pkg/multipass"
	"golang.org/x/crypto/ssh"
)

// devpod uses this to inject itself into the environment and
// route all communication through the commands standard output and input.
func Command() error {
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

	// get multipass instance info by machine ID (the instance name)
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
	sshClient, err := ssh.Dial("tcp", instance.Ipv4[0]+":22", config)
	if err != nil {
		return fmt.Errorf("create ssh client: %w", err)
	}
	defer sshClient.Close()

	session, err := sshClient.NewSession()
	if err != nil {
		return err
	}
	defer session.Close()
	session.Stdin, session.Stdout, session.Stderr = os.Stdin, os.Stdout, os.Stderr
	return session.Run(devPodCommand)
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
