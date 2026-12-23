package devpod

import (
	"fmt"
	"log"

	"github.com/minhio/devpod-provider-multipass/pkg/multipass"
)

// devpod calls this to start the multipass instance
func Start() error {
	log.Default().Printf("[devpod] start")

	opts, err := launchOptions()
	if err != nil {
		return err
	}

	machineID, err := machineIDFromEnv()
	if err != nil {
		return err
	}
	client, err := multipass.NewClient(opts.Path)
	if err != nil {
		return err
	}

	instance, err := client.GetInstance(machineID)
	if err != nil {
		return err
	}

	log.Default().Printf("[devpod] instance state: %s", instance.State)

	if instance.State == multipass.STATE_STOPPED {
		err := client.Set(machineID, multipass.CPUS, fmt.Sprint(opts.Cpus))
		if err != nil {
			return err
		}
		err = client.Set(machineID, multipass.DISK, opts.DiskSize)
		if err != nil {
			return err
		}
		err = client.Set(machineID, multipass.MEMORY, opts.Memory)
		if err != nil {
			return err
		}
	}

	return client.Start(machineID)
}
