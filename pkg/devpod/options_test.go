package devpod

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMounts(t *testing.T) {
	d := t.TempDir()
	file := filepath.Join(d, "file")
	if err := os.WriteFile(file, nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, spec := range []string{"relative", "->x", d + "->", d + "->a->b", d + ",", d + "->../x", file, filepath.Join(d, "absent")} {
		if _, err := parseMountArgs(spec); err == nil {
			t.Errorf("accepted %q", spec)
		}
	}
	mounts, err := parseMountArgs(d + "->project," + d + "->/srv/project," + d)
	if err != nil || len(mounts) != 3 || mounts[0].Target != "/home/devpod/project" || mounts[1].Target != "/srv/project" || mounts[2].Target != "" {
		t.Fatalf("mounts %v: %v", mounts, err)
	}
}

func TestLaunchOptions(t *testing.T) {
	for key, value := range map[string]string{
		MULTIPASS_PATH: "multipass", MULTIPASS_IMAGE: "lts", MULTIPASS_CPUS: "2",
		MULTIPASS_DISK_SIZE: "1073741824", MULTIPASS_MEMORY: "0.5G",
		MULTIPASS_FORWARD_PORTS: "",
	} {
		t.Setenv(key, value)
	}
	if _, err := launchOptions(); err != nil {
		t.Fatal(err)
	}
	for key, values := range map[string][]string{
		MULTIPASS_CPUS:          {"0", "-1", "many", "2147483648"},
		MULTIPASS_MEMORY:        {"511M", "1e9", "1.2", "-512M", "1T"},
		MULTIPASS_DISK_SIZE:     {"1023M", "0G", "4..2G", "999999999999G"},
		MULTIPASS_IMAGE:         {"--help"},
		MULTIPASS_FORWARD_PORTS: {"8080:80,8080"},
	} {
		for _, value := range values {
			t.Run(key+value, func(t *testing.T) {
				t.Setenv(key, value)
				if _, err := launchOptions(); err == nil {
					t.Errorf("accepted %s=%s", key, value)
				}
			})
		}
	}
}
