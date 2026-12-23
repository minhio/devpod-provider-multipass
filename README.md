# [Canonical Multipass](https://github.com/canonical/multipass) provider for [DevPod](https://github.com/loft-sh/devpod)

[![Open in DevPod!](https://devpod.sh/assets/open-in-devpod.svg)](https://devpod.sh/open#https://github.com/minhio/devpod-provider-multipass)

## Prerequisites

- Install [Multipass](https://github.com/canonical/multipass)
- Install [DevPod](https://github.com/loft-sh/devpod)

The provider verifies each SSH connection against the instance's Ed25519 host key. Custom images must let `multipass exec` read `/etc/ssh/ssh_host_ed25519_key.pub` and enable that key in the SSH server.

## Getting started

The provider is available for auto-installation using DevPod CLI

```sh
devpod provider add minhio/devpod-provider-multipass
devpod provider use minhio/devpod-provider-multipass
```

Or the desktop app

![desktop-app-add-provider](.github/assets/desktop-app-add-provider.gif)

## Customize the Multipass Instance

This provider has the following options

| NAME                | REQUIRED | DESCRIPTION                     | DEFAULT   |
|---------------------|----------|---------------------------------|-----------|
| MULTIPASS_PATH      | true     | Path to multipass binary.       | multipass |
| MULTIPASS_IMAGE     | true     | Image to launch.                | lts       |
| MULTIPASS_CPUS      | true     | Number of CPUs to allocate.     | 4         |
| MULTIPASS_DISK_SIZE | true     | Disk space to allocate.         | 40G       |
| MULTIPASS_MEMORY    | true     | Amount of memory to allocate.   | 8G        |
| MULTIPASS_MOUNTS    | false    | Comma separated list of mounts. |           |
| MULTIPASS_FORWARD_PORTS | false | Desktop TCP ports to forward to the VM. | disabled |

Use positive integer CPU counts, at least 1G of disk and 512M of memory. The image may need more space. See [Multipass launch options](https://canonical.com/multipass/docs/latest/reference/command-line-interface/launch/).

## Forward desktop TCP ports

Set this provider option before creating a machine. DevPod can save options per machine.

```sh
devpod provider set-options multipass -o 'MULTIPASS_FORWARD_PORTS=8080:80,3000,15432:5432'
```

| Desktop | Inside the Multipass VM |
|---------|-------------------------|
| `127.0.0.1:8080` | `127.0.0.1:80` |
| `127.0.0.1:3000` | `127.0.0.1:3000` |
| `127.0.0.1:15432` | `127.0.0.1:5432` |

Use comma-separated `LOCAL:REMOTE` or `PORT` entries. Ports must be decimal integers from 1 through 65535. Local ports must be unique. An empty value disables forwarding. The provider only listens on IPv4 loopback. Other programs on the desktop can reach these services, so keep service authentication enabled.

Each connection uses the existing host-key-verified SSH transport. The VM's SSH server must allow local TCP forwarding. A service bound to loopback **inside a devcontainer** needs to be published on the VM or forwarded with DevPod's container forwarding instead.

- Keep a DevPod SSH session open, for example an IDE using DevPod's SSH proxy, `devpod ssh <workspace>`, or `devpod machine ssh <machine>`. A standalone `devpod up --ide none` releases its forwards when it exits.
- Each port has one owner. If the port is occupied, the provider warns on stderr and retries every second while connected. Other ports and the SSH session continue. Use distinct desktop ports for different machines. A waiting session can claim a port when its owner exits.
- Active connections end with their owning session. Reconnect clients after a handoff. After a VM stop or a network disconnect, reopen SSH to reestablish the forwards. No background tunnel is installed.
- SSH setup has a 30-second timeout. Opening a forwarded connection has a 10-second timeout. Established connections have no provider idle timeout. While forwarding, the provider probes the SSH server every five seconds and closes an unresponsive connection after ten seconds without a reply.

## Mounts

`MULTIPASS_MOUNTS` is a comma separated list of `/absolute/local/path->/instance/path`.

- Relative instance path will be mounted in the `/home/devpod` directory.
- Omit both the arrow and target to use the Multipass default. Use explicit Linux targets for predictable paths on every host. Sources must be absolute, accessible directories.

Examples:

- `/Users/minh/.aws->/home/devpod/.aws`: local path `/Users/minh/.aws` mounts to instance path `/home/devpod/.aws`
  - `/Users/minh/.aws->.aws` is the same as above
- `/Users/minh`: local path `/Users/minh` uses the Multipass default target
- `C:\Users\minh->files` mounts to `/home/devpod/files`

On macOS, choose a directory Multipass can read, such as a project directory under your home folder. Verify mounts with `multipass info <machine>` after a restart. Multipass 1.17.2 on macOS can drop mounts during `multipass restart` if guest SSH resets. A stop followed by a start preserved them in testing.

For example, to mount user's local `/Users/minh/.aws` directory to the devcontainer:

- Set `MULTIPASS_MOUNTS`=`/Users/minh/.aws->/home/devpod/.aws`
- Configure devcontainer mounts

```json
{
    "name": "Ubuntu",
    "image": "mcr.microsoft.com/devcontainers/base:jammy",
    "mounts": [
        "source=/home/devpod/.aws,target=/home/vscode/.aws,type=bind,consistency=cached"
    ]
}
```

## Compatibility notes

On new machines the `devpod` user uses sudo for Docker. This keeps DevPod 0.6.15 using the same privileges for initial Docker installation and subsequent workspace metadata updates. Existing users and machines are left unchanged. If an older VM reports permission errors for a root-owned `workspace.json`, check the guest user's Docker group membership and metadata ownership.

If `devpod machine ssh` stays open after the VM stops, exit the client and reconnect after the VM starts. DevPod 0.6.15 can leave that CLI waiting after the provider has exited.

## Local verification

```sh
go test ./...
go test -race ./...
go vet ./...
go mod tidy -diff
govulncheck ./...
./hack/build-local.sh
python3 hack/integration.py
```

The build generates all five release binaries and `release/provider-local.yaml`. The opt-in integration test requires Python 3.9+, DevPod and a working Multipass daemon with mount support. It uses temporary DevPod settings, a random Ubuntu 24.04 VM (2 CPUs, 2G RAM, 12G disk), a temporary share under `release/` and three ephemeral desktop ports. It exercises HTTP, bidirectional TCP, simultaneous sessions, port contention, reconnection, stop/start, restart and deletion. It prints the machine name on startup and cleans up its VM after creation. Check that specific name if the test is forcibly interrupted.

For IDE verification, open two workspaces on the same test machine using DevPod's SSH proxy. Check a forwarded HTTP service, close the first session and retry from a fresh TCP connection while the second remains open. Closing both sessions should release the ports. Repeat with distinct port ranges on two machines and check the responses identify the correct guest.
