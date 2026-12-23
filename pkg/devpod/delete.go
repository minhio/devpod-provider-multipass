package devpod

import (
	"log"

	"github.com/minhio/devpod-provider-multipass/pkg/multipass"
)

// devpod calls this to delete the multipass instance
func Delete() error {
	log.Default().Printf("[devpod] delete")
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

	return client.Delete(machineID)
}
