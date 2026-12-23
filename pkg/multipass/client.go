package multipass

import (
	"encoding/json"
	"fmt"
	"log"
	"os/exec"
	"strings"
)

type client struct {
	executablePath string
}

func NewClient(executablePath string) (*client, error) {
	log.Default().Printf("[multipass] path: %s", executablePath)

	_, err := exec.LookPath(executablePath)
	if err != nil {
		return nil, err
	}

	client := client{
		executablePath: executablePath,
	}

	return &client, nil
}

func (c *client) GetInstance(name string) (*instanceInfo, error) {
	log.Default().Printf("[multipass] getting instance: %s", name)

	infoResult, err := c.Info(name)
	if err != nil {
		if strings.Contains(err.Error(), fmt.Sprintf("instance \"%s\" does not exist", name)) {
			log.Default().Printf("[multipass] instance not found: %s", name)
			return nil, &InstanceNotFound{name: name}
		}
		return nil, err
	}

	instInfo, found := infoResult.Info[name]
	if !found {
		return nil, &InstanceNotFound{name: name}
	}

	return &instInfo, nil
}

func (c *client) IsInstanceExist(name string) (bool, error) {
	_, err := c.GetInstance(name)
	if err != nil {
		if IsInstanceNotFound(err) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// Multipass may emit warnings on stderr even on successful JSON queries.
func (c *client) readJSON(result any, args ...string) error {
	log.Printf("[multipass] %s", args)
	cmd := exec.Command(c.executablePath, args...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("multipass %s: %w: %s %s", args[0], err, strings.TrimSpace(stderr.String()), strings.TrimSpace(string(out)))
	}
	if stderr.Len() > 0 {
		log.Print(stderr.String())
	}
	if err := json.Unmarshal(out, result); err != nil {
		return fmt.Errorf("multipass %s: %w", args[0], err)
	}
	return nil
}
