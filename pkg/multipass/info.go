package multipass

type mountInfo struct {
	SourcePath string `json:"source_path"`
}

type instanceInfo struct {
	Ipv4   []string             `json:"ipv4"`
	Mounts map[string]mountInfo `json:"mounts"`
	State  string               `json:"state"`
}

type infoResult struct {
	Info map[string]instanceInfo `json:"info"`
}

func (c *client) Info(name string) (*infoResult, error) {
	args := []string{"info", "--format", "json", name}

	var result infoResult
	if err := c.readJSON(&result, args...); err != nil {
		return nil, err
	}
	return &result, nil
}
