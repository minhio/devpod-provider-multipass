package devpod

import (
	"log"

	"github.com/minhio/devpod-provider-multipass/pkg/multipass"
)

// devpod calls this to stop the multipass instance
func Stop() error {
	log.Default().Printf("[devpod] stop")

	opts, err := OptsFromEnv()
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

	return client.Stop(machineID)
}
