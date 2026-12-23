"""Opt-in CLI test. Run after ./hack/build-local.sh with DevPod and Multipass on PATH."""
import concurrent.futures
import contextlib
import http.client
import json
import os
from pathlib import Path
import secrets
import socket
import subprocess
import tempfile
import time

RELEASE = Path(__file__).resolve().parents[1] / "release"
HOST = "127.0.0.1"
VM = "dp-forward-" + secrets.token_hex(6)
GUEST = """
import http.server, socketserver, sys, threading
class HTTP(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        self.send_response(200)
        self.end_headers()
        self.wfile.write(sys.argv[1].encode())
class Echo(socketserver.BaseRequestHandler):
    def handle(self):
        self.request.sendall(b"hello")
        while data := self.request.recv(65536):
            self.request.sendall(data)
        self.request.sendall(b"done")
for port, handler in [(80, HTTP), (5432, Echo), (int(sys.argv[2]), Echo)]:
    server = socketserver.ThreadingTCPServer(("127.0.0.1", port), handler)
    threading.Thread(target=server.serve_forever).start()
"""


def run(*args, timeout=600):
    result = subprocess.run(args, capture_output=True, text=True, timeout=timeout)
    if result.returncode:
        raise RuntimeError(f"{args[:3]} failed: {result.stdout} {result.stderr}")
    return result.stdout


def eventually(check, timeout=30):
    deadline = time.monotonic() + timeout
    while True:
        try:
            if check():
                return
        except (OSError, http.client.HTTPException):
            pass
        if time.monotonic() > deadline:
            raise TimeoutError(f"timed out waiting for {check}")
        time.sleep(0.2)


def http_ok(port):
    conn = http.client.HTTPConnection(HOST, port, timeout=2)
    try:
        conn.request("GET", "/")
        return conn.getresponse().read() == VM.encode()
    finally:
        conn.close()


def echo(port):
    data = os.urandom(128 * 1024)
    with socket.create_connection((HOST, port), timeout=8) as conn:
        with conn.makefile("rb") as stream:
            if stream.read(5) != b"hello":
                raise ValueError("missing TCP greeting")
            conn.sendall(data)
            conn.shutdown(socket.SHUT_WR)
            if stream.read() != data + b"done":
                raise ValueError("TCP data mismatch")
    return True


def boot_id():
    result = subprocess.run(["multipass", "exec", VM, "--", "cat",
                             "/proc/sys/kernel/random/boot_id"],
                            capture_output=True, text=True, timeout=30)
    return result.stdout.strip() if result.returncode == 0 else ""


def reserved():
    listener = socket.socket()
    listener.bind((HOST, 0))
    listener.listen()
    return listener


def closed(port):
    with socket.socket() as conn:
        conn.settimeout(1)
        return conn.connect_ex((HOST, port)) != 0


@contextlib.contextmanager
def session():
    # Bound the parent CLI as well. DevPod 0.6.15 can wait indefinitely if
    # the machine stops while its inner stdio SSH session is still running.
    with tempfile.TemporaryDirectory() as folder:
        ready = Path(folder) / "session.log"
        with ready.open("wb") as output, subprocess.Popen(
            ["devpod", "machine", "ssh", VM, "--command", "echo ready; sleep 300"],
            stdin=subprocess.DEVNULL, stdout=output
        ) as client:
            try:
                # A short-lived agent injection command can also open ports.
                # Wait for the actual session before testing listener ownership.
                eventually(lambda: b"ready" in ready.read_bytes(), timeout=120)
                yield client
            finally:
                if client.poll() is None:
                    client.terminate()
                    try:
                        client.wait(timeout=5)
                    except subprocess.TimeoutExpired:
                        client.kill()


def check_machine(share):
    with reserved() as web, reserved() as same, reserved() as db:
        http, tcp, sql = [s.getsockname()[1] for s in (web, same, db)]
        ports = f"{http}:80,{tcp},{sql}:5432"
        run("devpod", "context", "create", VM)
        run("devpod", "provider", "add", RELEASE / "provider-local.yaml",
            "-o", "MULTIPASS_IMAGE=24.04", "-o", "MULTIPASS_MEMORY=2G",
            "-o", "MULTIPASS_CPUS=2", "-o", "MULTIPASS_DISK_SIZE=12G",
            "-o", f"MULTIPASS_FORWARD_PORTS={ports}",
            "-o", f"MULTIPASS_MOUNTS={share}->probe",
            "-o", "INJECT_GIT_CREDENTIALS=false", "-o", "INJECT_DOCKER_CREDENTIALS=false")
        if VM in instances():
            raise RuntimeError("name collision")
        print("Creating", VM, ports, flush=True)
        run("devpod", "machine", "create", VM)
        try:
            def start_services():
                run("multipass", "exec", VM, "--", "sudo", "systemd-run", "--collect",
                    "python3", "-c", GUEST, VM, str(tcp))

            def disconnected():
                return all(closed(p) for p in (http, tcp, sql))

            start_services()
            marker = run("multipass", "exec", VM, "--", "sudo", "-u", "devpod",
                         "cat", "/home/devpod/probe/marker")
            if marker != VM:
                raise ValueError("mount mismatch")
            web.close()
            same.close()
            # Keep the SQL listener occupied while the other two come up.
            with session() as owner:
                eventually(lambda: http_ok(http), timeout=120)
                eventually(lambda: echo(tcp))
                db.close()
                eventually(lambda: echo(sql))
                with concurrent.futures.ThreadPoolExecutor(8) as pool:
                    list(pool.map(echo, [tcp, sql] * 10))
                with session() as standby:
                    if standby.poll() is not None:
                        raise RuntimeError("second session failed")
                    owner.terminate()
                    owner.wait(timeout=10)
                    eventually(lambda: http_ok(http))
                    eventually(lambda: echo(sql))
            eventually(disconnected)
            print("Traffic, contention, disconnect passed", flush=True)
            with session():
                eventually(lambda: http_ok(http))
                with socket.create_connection((HOST, sql), timeout=5) as active:
                    if active.recv(5, socket.MSG_WAITALL) != b"hello":
                        raise ValueError("idle connection failed")
                    run("devpod", "machine", "stop", VM)
                    eventually(disconnected)
                    try:
                        if active.recv(1):
                            raise ValueError("connection survived stop")
                    except ConnectionResetError:
                        pass
            run("devpod", "machine", "start", VM)
            start_services()
            with session():
                eventually(lambda: http_ok(http))
                previous = boot_id()
                if not previous:
                    raise RuntimeError("could not read boot ID")
                run("multipass", "restart", VM)
                eventually(disconnected)
            # Multipass may return before SSH is ready on the next boot.
            eventually(lambda: boot_id() not in ("", previous), timeout=120)
            start_services()
            with session():
                eventually(lambda: http_ok(http))
                run("devpod", "machine", "delete", VM)
                start = time.monotonic()
                eventually(disconnected, timeout=20)
                print(f"Ports closed {time.monotonic()-start:.1f}s after deletion")
            if VM in instances():
                raise RuntimeError("VM survived delete")
            print("Stop, start, restart and delete passed")
        finally:
            if VM in instances():
                run("multipass", "delete", "--purge", VM)


def instances():
    return {item["name"] for item in json.loads(run("multipass", "list", "--format", "json"))["list"]}


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as home, tempfile.TemporaryDirectory(dir=RELEASE) as share:
        os.environ.update(HOME=home, USERPROFILE=home, DEVPOD_HOME=str(Path(home) / ".devpod"))
        for key in ("SSH_AUTH_SOCK", "DOCKER_CONFIG", "GH_TOKEN", "GITHUB_TOKEN"):
            os.environ.pop(key, None)
        (Path(share) / "marker").write_text(VM)
        check_machine(share)
