package devpod

import (
	"fmt"
	"log"
	"os"

	"github.com/minhio/devpod-provider-multipass/pkg/multipass"
)

// devpod calls this to get the status of the multipass instance
// and expect the response to be returned via stdout
func Status() error {
	log.Default().Printf("[devpod] status")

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

	instance, err := client.GetInstance(machineID)
	if err != nil {
		if _, ok := err.(*multipass.InstanceNotFound); ok {
			_, err = fmt.Fprint(os.Stdout, NOTFOUND)
			return err
		}
		return err
	}

	status := machineStatus(instance.State)

	log.Default().Printf("[devpod] status: %s", status)
	_, err = fmt.Fprint(os.Stdout, status)
	return err
}

// A machine in an unfamiliar state may still exist. Don't trigger recreation.
func machineStatus(state string) string {
	if status, ok := statusMap[state]; ok {
		return status
	}
	return BUSY
}
