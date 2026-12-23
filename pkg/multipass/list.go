package multipass

type listResult struct {
	List []struct {
		Ipv4    []string `json:"ipv4"`
		Name    string   `json:"name"`
		Release string   `json:"release"`
		State   string   `json:"state"`
	} `json:"list"`
}

func (c *client) List() (*listResult, error) {
	args := []string{"list", "--format", "json"}

	var result listResult
	if err := c.readJSON(&result, args...); err != nil {
		return nil, err
	}
	return &result, nil
}
