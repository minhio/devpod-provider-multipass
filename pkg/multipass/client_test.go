package multipass

import (
	"fmt"
	"os"
	"testing"
)

// Run the test executable as a portable fake Multipass CLI.
func TestMain(m *testing.M) {
	if os.Getenv("GO_TEST_FAKE_MULTIPASS") == "1" {
		fmt.Fprintln(os.Stderr, "warning: new version")
		switch os.Args[1] {
		case "info":
			fmt.Println(`{"info":{"vm":{"state":"Running"}}}`)
		case "version":
			fmt.Println(`{"multipass":"1.17"}`)
		case "list":
			fmt.Println(`{"list":[{"name":"vm"}]}`)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestJSONQueries(t *testing.T) {
	t.Setenv("GO_TEST_FAKE_MULTIPASS", "1")
	c, err := NewClient(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	if info, err := c.GetInstance("vm"); err != nil || info.State != "Running" {
		t.Fatalf("info %v: %v", info, err)
	}
	if _, err := c.GetInstance("absent"); !IsInstanceNotFound(err) {
		t.Fatalf("missing machine: %v", err)
	}
	if v, err := c.Version(); err != nil || v.Multipass != "1.17" {
		t.Fatalf("version %v: %v", v, err)
	}
	if l, err := c.List(); err != nil || len(l.List) != 1 {
		t.Fatalf("list %v: %v", l, err)
	}
}
