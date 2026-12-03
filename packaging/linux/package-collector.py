#!/usr/bin/env python3
"""Build the headless Debian package from the same daemon as the desktop."""
from pathlib import Path
import shutil
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[2]
FILES = (
    ("build/bin/infradesktopd-collector", "usr/lib/infradesktop/infradesktopd", 0o755),
    ("build/bin/infranet-inspect-collector", "usr/bin/infranet-inspect", 0o755),
    ("packaging/linux/infradesktopd@.service", "usr/lib/systemd/system/infradesktopd@.service", 0o644),
    ("packaging/linux/provision-vault", "usr/lib/infradesktop/provision-vault", 0o755),
    ("packaging/linux/infradesktop-collector-tmpfiles.conf",
     "usr/lib/tmpfiles.d/infradesktop-collector.conf", 0o644),
    ("packaging/linux/collector-relay-policy", "usr/lib/infradesktop/collector-relay-policy", 0o755),
    ("packaging/linux/install-collector", "usr/lib/infradesktop/install-collector", 0o755),
    ("packaging/linux/measure-collector", "usr/lib/infradesktop/measure-collector", 0o755),
)


def build():
    version = (ROOT / "VERSION").read_text().strip()
    architecture = subprocess.check_output(["dpkg", "--print-architecture"], text=True).strip()
    output = ROOT / f"build/infradesktop-coletor_{version}_{architecture}.deb"
    with tempfile.TemporaryDirectory(prefix="collector-package-", dir=ROOT / "build") as path:
        stage = Path(path)
        stage.chmod(0o755)
        for source, target, mode in FILES:
            dest = stage / target
            dest.parent.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(ROOT / source, dest)
            dest.chmod(mode)
        for directory in (entry for entry in stage.rglob("*") if entry.is_dir()):
            directory.chmod(0o755)
        control = stage / "DEBIAN/control"
        control.parent.mkdir()
        control.write_text(
            f"Package: infradesktop-coletor\nVersion: {version}\nArchitecture: {architecture}\n"
            "Section: net\nPriority: optional\nMaintainer: InfraNet <noreply@localhost>\n"
            "Depends: systemd, openssh-server, openssl, python3, libc6, libwebp7\nConflicts: infradesktop\n"
            "Description: InfraNet headless network collector\n"
        )
        subprocess.run(["dpkg-deb", "--root-owner-group", "--build", stage, output], check=True)
    for flag in ["--info", "--contents"]:
        subprocess.run(["dpkg-deb", flag, output], check=True)


if __name__ == "__main__":
    build()
