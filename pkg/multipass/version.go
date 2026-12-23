package multipass

type versionResult struct {
	Multipass  string `json:"multipass"`
	Multipassd string `json:"multipassd"`
}

func (c *client) Version() (*versionResult, error) {
	args := []string{"version", "--format", "json"}

	var result versionResult
	if err := c.readJSON(&result, args...); err != nil {
		return nil, err
	}
	return &result, nil
}
