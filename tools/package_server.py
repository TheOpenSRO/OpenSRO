#!/usr/bin/env python3
"""Build the standalone server downloads on the Linux release runner."""
import os
from pathlib import Path
import re
import socket
import subprocess
import sys
import tempfile
import time
from zipfile import ZipFile, ZIP_DEFLATED

ROOT = Path(__file__).resolve().parents[1]
SERVER = ROOT / "server"
TOOLS = ("export-leveldata", "export-refdata", "export-navmesh", "import-refdata")
TARGETS = (("linux", "linux", "amd64"), ("windows", "windows", "amd64"), ("macos", "darwin", "arm64"))


def go(env, *args):
    return subprocess.check_output(["go", *args], env=env, cwd=SERVER, text=True).strip()


def notices(env):
    """Collect the notices for modules actually linked on this platform."""
    modules = go(env, "list", "-deps", "-tags=standalone",
                 "-f", "{{if .Module}}{{if not .Module.Main}}{{.Module.Path}} {{.Module.Dir}}{{end}}{{end}}",
                 *("./cmd/" + cmd for cmd in ("server", *TOOLS)))
    sources = {"Go": Path(go(env, "env", "GOROOT"))}
    for row in modules.splitlines():
        if row:
            name, directory = row.split(" ", 1)
            sources[name] = Path(directory)
    for name, directory in sorted(sources.items()):
        files = sorted(p for p in directory.iterdir() if p.name.startswith(("LICENSE", "NOTICE", "COPYING")))
        if not files:
            raise RuntimeError(f"No license for {name}")
        for file in files:
            yield f"{name} / {file.name}\n\n{file.read_text()}\n"


def smoke(binary, version):
    """Run the shipped default, independent of a developer database or checkout."""
    with tempfile.TemporaryDirectory() as work:
        log = Path(work) / "output"
        with log.open("wb") as stream:
            proc = subprocess.Popen([binary], cwd=work, stdout=stream, stderr=subprocess.STDOUT,
                                    env={"HOME": work, "TRUESRO_METRICS_ADDR": ""})
            try:
                for _ in range(200):
                    out = log.read_text()
                    if "gateway listening" in out or proc.poll() is not None:
                        break
                    time.sleep(0.05)
                if not all(s in out for s in (version, "in-memory storage ready", "gateway listening",
                                               "addr=127.0.0.1:15779")):
                    raise RuntimeError(out)
                with socket.create_connection(("127.0.0.1", 15779), timeout=3):
                    pass
            finally:
                if proc.poll() is None:
                    proc.terminate()
                    try:
                        proc.wait(timeout=15)
                    except subprocess.TimeoutExpired:
                        proc.kill()
                        proc.wait()
                        raise
            if proc.returncode:
                raise RuntimeError(log.read_text())


def package(destination, version):
    if not re.fullmatch(r"v[0-9]+\.[0-9]+\.[0-9]+|dev", version):
        raise ValueError("Expected a release tag or dev")
    destination.mkdir(parents=True, exist_ok=True)
    for platform, system, arch in TARGETS:
        env = dict(os.environ, CGO_ENABLED="0", GOOS=system, GOARCH=arch)
        folder = "truesro-server-" + platform
        suffix = ".exe" if system == "windows" else ""
        output = destination / (folder + ".zip")
        print("Building", output, flush=True)
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp) / folder
            tools = root / "tools"
            tools.mkdir(parents=True)
            binary = root / ("truesro-server" + suffix)
            go(env, "build", "-trimpath", "-buildvcs=true", "-tags=standalone",
               "-ldflags", "-s -w -X main.version=" + version, "-o", str(binary), "./cmd/server")
            go(env, "build", "-trimpath", "-ldflags", "-s -w", "-o", str(tools) + "/",
               *("./cmd/" + tool for tool in TOOLS))
            with ZipFile(output, "w", ZIP_DEFLATED) as archive:
                archive.writestr(folder + "/pk2/", b"")
                archive.write(binary, folder + "/" + binary.name)
                for tool in TOOLS:
                    archive.write(tools / (tool + suffix), folder + "/tools/" + tool + suffix)
                archive.write(ROOT / "LICENSE", folder + "/LICENSE.txt")
                archive.write(SERVER / "DOWNLOAD.txt", folder + "/README.txt")
                archive.writestr(folder + "/THIRD-PARTY.txt", "\n".join(notices(env)))
            with ZipFile(output) as archive:
                mode = archive.getinfo(folder + "/" + binary.name).external_attr >> 16
                if archive.testzip() or not (mode & 0o111):
                    raise RuntimeError(f"Invalid server package {output}")
            if platform == "linux":
                smoke(binary, version)


if __name__ == "__main__":
    package(Path(sys.argv[1]).resolve(), sys.argv[2])
