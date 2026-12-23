package devpod

import (
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/minhio/devpod-provider-multipass/pkg/multipass"
)

// Keep the Multipass default user. Do not pre-add devpod to the docker
// group: DevPod installs Docker via sudo and creates root-owned workspace
// metadata. It must still detect that sudo is needed on subsequent SSH runs.
func generateCloudInit(pubKey string) string {
	return `
users:
- default
- name: devpod
  sudo: ALL=(ALL) NOPASSWD:ALL
  shell: /bin/bash
  groups:
    - sudo
  ssh_authorized_keys:
    - ` + pubKey
}

// devpod calls this to create the multipass instance
func Create() error {
	log.Default().Printf("[devpod] create")

	machineID, err := machineIDFromEnv()
	if err != nil {
		return err
	}
	folder, err := fromEnvOrError("MACHINE_FOLDER")
	if err != nil {
		return err
	}

	// get multipass options from env vars
	opts, err := launchOptions()
	if err != nil {
		return err
	}

	// init multipass client
	client, err := multipass.NewClient(opts.Path)
	if err != nil {
		return err
	}

	instanceExists, err := client.IsInstanceExist(machineID)
	if err != nil {
		return err
	}

	// only create instance if it doesn't exist
	if instanceExists {
		return fmt.Errorf("instance %s already exist", machineID)
	}

	// parse mount args
	mounts, err := parseMountArgs(opts.Mounts)
	if err != nil {
		return err
	}

	// create the machine folder where we will write the cloud-init.yaml
	// and private/public key to
	// this is located in ~/.devpod/contexts/default/machines/<machine id>
	err = os.MkdirAll(folder, 0700)
	if err != nil {
		return err
	}

	publicKey, err := machinePublicKey(folder)
	if err != nil {
		return fmt.Errorf("prepare machine key: %w", err)
	}

	// generate cloud-init with public key
	cloudInitStr := generateCloudInit(string(publicKey))

	// write cloud-init.yaml to machine folder
	cloudInitFilePath := filepath.Join(folder, "cloud-init.yaml")
	err = os.WriteFile(cloudInitFilePath, []byte(cloudInitStr), 0644)
	if err != nil {
		return err
	}

	// launch the multipass instance
	err = client.Launch(
		multipass.SetLaunchName(machineID),
		multipass.SetLaunchCpus(opts.Cpus),
		multipass.SetLaunchDisk(opts.DiskSize),
		multipass.SetLaunchMemory(opts.Memory),
		multipass.SetLaunchCloudInit(cloudInitFilePath),
		multipass.SetMounts(mounts),
		multipass.SetLaunchImage(opts.Image),
	)
	if err != nil {
		return err
	}

	return nil
}
