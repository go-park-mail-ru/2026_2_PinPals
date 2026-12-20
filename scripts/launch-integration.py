"""Start instrumented real service processes for the HTTP integration suite."""
import contextlib
import os
import pathlib
import shutil
import signal
import socket
import subprocess
import sys
import time
import urllib.request


def unused_ports(count):
    with contextlib.ExitStack() as stack:
        sockets = [stack.enter_context(socket.socket()) for _ in range(count)]
        for sock in sockets:
            sock.bind(("127.0.0.1", 0))
        return [sock.getsockname()[1] for sock in sockets]


def ready(url, process):
    for _ in range(300):
        if process.poll() is not None:
            raise RuntimeError(f"service stopped while starting: {process.args}")
        try:
            with urllib.request.urlopen(url, timeout=1) as response:
                if response.status == 200:
                    return
        except OSError:
            time.sleep(0.1)
    raise RuntimeError(f"service never became ready: {url}")


def main():
    directory = pathlib.Path(sys.argv[1]).resolve()
    src = pathlib.Path.cwd()
    bins = directory / "bin"
    coverage = directory / "cov"
    coverage.mkdir(parents=True, exist_ok=True)
    storage = directory / "images"
    shutil.copytree(src / "templates", storage, dirs_exist_ok=True)
    services = ["auth_service", "pin_service", "user_service", "chat_service", "social_service", "gateway"]
    grpc_services = {"auth_service", "pin_service", "user_service", "chat_service", "social_service"}
    ports = dict(zip(services, unused_ports(len(services)), strict=True))
    metrics = dict(zip(services, unused_ports(len(services)), strict=True))
    origin = f"http://127.0.0.1:{ports['gateway']}"
    local = lambda name: f"http://127.0.0.1:{ports[name]}"
    settings = dict(os.environ, GOCOVERDIR=str(coverage), APP_BASE_URL=origin, LOG_LEVEL="warn",
                    IMAGE_DIR=str(storage), AUTH_JWT_SECRET="local-integration-signing-key-only-2026",
                    CORS_ALLOWED_ORIGINS=origin)
    for service in grpc_services:
        settings[service.removesuffix("_service").upper() + "_GRPC_ADDR"] = f"127.0.0.1:{ports[service]}"

    with contextlib.ExitStack() as stack:
        processes = []
        try:
            for name in services:
                output = stack.enter_context((directory / f"{name}.log").open("w"))
                env = dict(settings, APP_PORT=str(ports[name]), GRPC_PORT=str(ports[name]),
                           METRICS_PORT=str(metrics[name]))
                process = subprocess.Popen([str(bins / name)], env=env, stdout=output, stderr=output)
                processes.append(process)
                ready(f"http://127.0.0.1:{metrics[name]}/metrics" if name in grpc_services else local(name) + "/healthz",
                      process)
            subprocess.run([sys.executable, "scripts/functional.py"], check=True,
                           env=dict(settings, TEST_ORIGIN=origin))
            if os.environ.get("PINPALS_REALTIME_TEST") == "1":
                subprocess.run([sys.executable, "scripts/realtime_test.py"], check=True,
                               env=dict(settings, TEST_ORIGIN=origin))
        finally:
            for process in reversed(processes):
                if process.poll() is None:
                    process.send_signal(signal.SIGTERM)
            for process in reversed(processes):
                try:
                    process.wait(timeout=12)
                except subprocess.TimeoutExpired:
                    process.kill()
                    process.wait()


if __name__ == "__main__":
    main()
