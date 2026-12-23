package multipass

import "os/exec"

func (c *client) SSHHostKey(name string) ([]byte, error) {
	return exec.CommandContext(c.ctx, c.executablePath, "exec", name, "--", "cat", "/etc/ssh/ssh_host_ed25519_key.pub").Output()
}
