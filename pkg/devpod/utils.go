package devpod

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/minhio/devpod-provider-multipass/pkg/multipass"
)

func parseMountArgs(value string) ([]multipass.MountArg, error) {
	if value == "" {
		return nil, nil
	}
	var mounts []multipass.MountArg
	for _, spec := range strings.Split(value, ",") {
		source, target, explicit := strings.Cut(spec, "->")
		source, target = strings.TrimSpace(source), strings.TrimSpace(target)
		if !filepath.IsAbs(source) || (explicit && target == "") || strings.Contains(target, "->") {
			return nil, fmt.Errorf("invalid %s entry %q: expected absolute directory or directory->target", MULTIPASS_MOUNTS, spec)
		}
		info, err := os.Stat(source)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", MULTIPASS_MOUNTS, err)
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("%s: %q is not a directory", MULTIPASS_MOUNTS, source)
		}
		// Targets are Linux paths, including on Windows hosts.
		if explicit {
			target = path.Clean(target)
			if target == ".." || strings.HasPrefix(target, "../") {
				return nil, fmt.Errorf("%s: relative target %q escapes /home/devpod", MULTIPASS_MOUNTS, target)
			}
			if !path.IsAbs(target) {
				target = path.Join("/home/devpod", target)
			}
		}
		mounts = append(mounts, multipass.MountArg{Source: filepath.Clean(source), Target: target})
	}
	return mounts, nil
}
