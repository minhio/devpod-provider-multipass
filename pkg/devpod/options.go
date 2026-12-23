package devpod

import (
	"fmt"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
)

const (
	MULTIPASS_FORWARD_PORTS = "MULTIPASS_FORWARD_PORTS"
	MULTIPASS_PATH          = "MULTIPASS_PATH"
	MULTIPASS_IMAGE         = "MULTIPASS_IMAGE"
	MULTIPASS_CPUS          = "MULTIPASS_CPUS"
	MULTIPASS_DISK_SIZE     = "MULTIPASS_DISK_SIZE"
	MULTIPASS_MEMORY        = "MULTIPASS_MEMORY"
	MULTIPASS_MOUNTS        = "MULTIPASS_MOUNTS"
)

type Options struct {
	Path     string // Path to multipass executable
	Image    string // --image arg passed into multipass launch command
	Cpus     int    // --cpus arg passed into multipass launch command
	DiskSize string // --disk arg passed into multipass launch command
	Memory   string // --memory arg passed into multipass launch command
	Mounts   string // host to multipass instance mounts
}

func OptsFromEnv() (*Options, error) {
	opts := &Options{}

	var err error

	opts.Path, err = fromEnvOrError(MULTIPASS_PATH)
	if err != nil {
		return nil, err
	}

	opts.Image, err = fromEnvOrError(MULTIPASS_IMAGE)
	if err != nil {
		return nil, err
	}

	cpus, err := fromEnvOrError(MULTIPASS_CPUS)
	if err != nil {
		return nil, err
	}

	opts.Cpus, err = strconv.Atoi(cpus)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", MULTIPASS_CPUS, err)
	}

	opts.DiskSize, err = fromEnvOrError(MULTIPASS_DISK_SIZE)
	if err != nil {
		return nil, err
	}

	opts.Memory, err = fromEnvOrError(MULTIPASS_MEMORY)
	if err != nil {
		return nil, err
	}

	opts.Mounts = os.Getenv(MULTIPASS_MOUNTS)

	return opts, nil
}

func fromEnvOrError(name string) (string, error) {
	val := os.Getenv(name)
	if val == "" {
		return "", fmt.Errorf(
			"couldn't find option %s in environment, please make sure %s is defined",
			name,
			name,
		)
	}

	return val, nil
}

func machineIDFromEnv() (string, error) {
	id, err := fromEnvOrError("MACHINE_ID")
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(id, "-") {
		return "", fmt.Errorf("invalid machine ID %q", id)
	}
	return id, nil
}

// Keep launch constraints out of stop, status and delete for older machines.
func launchOptions() (*Options, error) {
	opts, err := OptsFromEnv()
	if err != nil {
		return nil, err
	}
	if _, err := parseForwards(os.Getenv(MULTIPASS_FORWARD_PORTS)); err != nil {
		return nil, err
	}
	if opts.Cpus < 1 || opts.Cpus > math.MaxInt32 {
		return nil, fmt.Errorf("%s must be a positive 32-bit integer", MULTIPASS_CPUS)
	}
	if !validSize(opts.DiskSize, 1<<30) {
		return nil, fmt.Errorf("%s must be at least 1G (bytes or K/M/G)", MULTIPASS_DISK_SIZE)
	}
	if !validSize(opts.Memory, 512<<20) {
		return nil, fmt.Errorf("%s must be at least 512M (bytes or K/M/G)", MULTIPASS_MEMORY)
	}
	if strings.HasPrefix(opts.Image, "-") {
		return nil, fmt.Errorf("invalid %s %q", MULTIPASS_IMAGE, opts.Image)
	}
	return opts, nil
}

var sizePattern = regexp.MustCompile(`(?i)^([0-9]+(?:\.[0-9]+)?)([KMG]?)B?$`)

func validSize(value string, minimum float64) bool {
	parts := sizePattern.FindStringSubmatch(value)
	if parts == nil || (parts[2] == "" && strings.Contains(parts[1], ".")) {
		return false
	}
	n, err := strconv.ParseFloat(parts[1], 64)
	if err != nil {
		return false
	}
	switch strings.ToUpper(parts[2]) {
	case "K":
		n *= 1 << 10
	case "M":
		n *= 1 << 20
	case "G":
		n *= 1 << 30
	}
	return n >= minimum && n < 1<<63
}
