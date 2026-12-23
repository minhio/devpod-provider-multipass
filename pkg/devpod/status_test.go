package devpod

import "testing"

func TestMachineStatus(t *testing.T) {
	for state, want := range map[string]string{
		"Running": RUNNING, "Stopped": STOPPED, "Suspended": STOPPED,
		"Deleted": NOTFOUND, "Restarting": BUSY, "Unknown": BUSY, "": BUSY, "NewState": BUSY,
	} {
		if got := machineStatus(state); got != want {
			t.Errorf("state %q: got %q, want %q", state, got, want)
		}
	}
}
