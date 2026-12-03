package collectorssh

// verifiedCollectorBundle is the privileged bootstrap (Python) that copies the
// selected collector bundle to a root-owned directory and checks it against the
// manifest linked into the desktop binary before anything runs as root.
const verifiedCollectorBundle = `"""Privileged bootstrap for the exact collector bundle selected by the desktop."""
import hashlib
import os
from pathlib import Path
import re
import stat
import subprocess
import sys
import tempfile

MANIFEST = ("install-collector", "infradesktop-coletor.deb")
ENV = {"PATH": "/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL": "C"}


def copy_regular(source, destination, maximum):
    fd = os.open(source, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
    digest = hashlib.sha256()
    with os.fdopen(fd, "rb") as original, destination.open("xb") as copy:
        info = os.fstat(original.fileno())
        if not stat.S_ISREG(info.st_mode) or not 0 < info.st_size <= maximum:
            raise ValueError("invalid staged collector file")
        remaining = maximum
        while chunk := original.read(min(1 << 20, remaining + 1)):
            remaining -= len(chunk)
            if remaining < 0:
                raise ValueError("staged collector file exceeded size limit")
            copy.write(chunk)
            digest.update(chunk)
    return digest.hexdigest()


def verify_bundle(source, target, expected):
    for name, digest, limit in zip(MANIFEST, expected, (1 << 20, 256 << 20), strict=True):
        if not re.fullmatch(r"[a-f0-9]{64}", digest):
            raise ValueError("collector manifest missing or invalid")
        if copy_regular(source / name, target / name, limit) != digest:
            raise ValueError("collector manifest mismatch")


def installer_args(action, directory, ticket):
    package = directory / MANIFEST[1]
    if action == "fresh":
        return ["--app-fresh", package, directory / "machine.pub", ticket]
    if action == "update":
        return ["--app-update", package]
    if action in {"finish", "rollback"}:
        return ["--app-" + action, ticket]
    raise ValueError("invalid collector installation action")


def main(action, ticket, installer_sum, package_sum, machine_sum):
    if os.geteuid() != 0 or not re.fullmatch(r"[a-f0-9]{32}", ticket):
        raise ValueError("invalid privilege or collector ticket")
    os.umask(0o077)
    source = Path("/tmp") / ("infradesktop-" + ticket)
    with tempfile.TemporaryDirectory(prefix="infradesktop-bundle-", dir="/run") as root:
        target = Path(root)
        verify_bundle(source, target, (installer_sum, package_sum))
        if action in {"fresh", "finish", "rollback"}:
            if copy_regular(source / "machine.pub", target / "machine.pub", 4096) != machine_sum:
                raise ValueError("collector machine identity mismatch")
        operation = machine_sum[:32]
        run_installer(action, target, operation)
        if action == "fresh":
            print("INFRANET_PAIRING_READY", flush=True)
            final = sys.stdin.readline(32).strip()
            if final not in {"finish", "rollback"}:
                raise ValueError("collector pairing action absent or invalid")
            run_installer(final, target, operation)


def run_installer(action, target, operation):
    command = ["/usr/bin/python3", "-I", target / MANIFEST[0], *installer_args(action, target, operation)]
    subprocess.run(command, env=ENV, check=True, stdin=subprocess.DEVNULL)


if __name__ == "__main__":
    try:
        main(*sys.argv[1:])
    except (OSError, ValueError, subprocess.CalledProcessError):
        sys.exit(1)
`
