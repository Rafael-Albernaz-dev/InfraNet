#!/usr/bin/env python3
"""Install the checked development package over the technician's existing state."""

import datetime
import hashlib
import os
from pathlib import Path
import pwd
import sqlite3
import subprocess
import sys
import tempfile
import time


ROOT = Path(__file__).resolve().parents[2]
BINARIES = {
    "infradesktop": "/usr/bin/infradesktop",
    "infradesktopd": "/usr/lib/infradesktop/infradesktopd",
    "infranet-inspect": "/usr/bin/infranet-inspect",
    "infranet-inspect-mcp": "/usr/bin/infranet-inspect-mcp",
}


def run(*argv):
    subprocess.run(argv, check=True)


def databases(state):
    return sorted(
        path for path in state.rglob("*.db") if path.is_file() and not path.is_symlink()
    )


def check_database(connection):
    if connection.execute("PRAGMA quick_check").fetchall() != [("ok",)]:
        raise RuntimeError("SQLite quick_check falhou")


def make_backups(sources, state, destination):
    for source in sources:
        target = destination / source.relative_to(state)
        target.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
        fd = os.open(target, os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600)
        os.close(fd)
        with sqlite3.connect(source.as_uri() + "?mode=ro", uri=True) as src:
            with sqlite3.connect(target) as backup:
                src.backup(backup)
                check_database(backup)
        if target.stat().st_mode & 0o777 != 0o600:
            raise RuntimeError("backup com permissões inesperadas")
    print(f"Backups SQLite 0600 com quick_check: {len(sources)}", flush=True)


def verify_binaries():
    for binary, installed in BINARIES.items():
        source = ROOT / "build/bin" / binary
        with source.open("rb") as expected_file, Path(installed).open("rb") as installed_file:
            expected = hashlib.file_digest(expected_file, "sha256").digest()
            actual = hashlib.file_digest(installed_file, "sha256").digest()
        if actual != expected:
            raise RuntimeError(f"hash do pacote instalado diverge para {binary}")
    print(f"Hashes de binários conferidos: {len(BINARIES)}/{len(BINARIES)}", flush=True)


def wait_for_daemon(service):
    for _attempt in range(30):
        p = subprocess.run([BINARIES["infranet-inspect"], "status", "--json"],
                           capture_output=True, check=False)
        if p.returncode == 0:
            run("systemctl", "is-active", "--quiet", service)
            return
        time.sleep(1)
    raise RuntimeError("daemon não respondeu após o restart")


def migration_history(connection):
    table = connection.execute(
        "SELECT 1 FROM sqlite_schema WHERE type='table' AND name='schema_migrations'"
    ).fetchone()
    if table is None:
        return []
    return connection.execute(
        "SELECT version, checksum FROM schema_migrations ORDER BY version"
    ).fetchall()


def verify_installed_state(sources, state, backups):
    for source in sources:
        backup = backups / source.relative_to(state)
        with sqlite3.connect(backup.as_uri() + "?mode=ro", uri=True) as old:
            expected = migration_history(old)
        with sqlite3.connect(source.as_uri() + "?mode=ro", uri=True) as db:
            check_database(db)
            actual = migration_history(db)
        if actual[:len(expected)] != expected:
            raise RuntimeError("histórico de migrações diverge do backup")
    print(f"Bancos com quick_check e histórico de migrações preservado: {len(sources)}", flush=True)


def main():
    uid = os.getuid()
    if uid == 0:
        raise RuntimeError("execute make install-test no usuário que usa o aplicativo")
    if subprocess.run(["sudo", "-n", "-v"], check=False).returncode:
        raise RuntimeError("sudo exige senha. Faça sudo -v no seu terminal e repita make install-test")
    username = pwd.getpwuid(uid).pw_name
    service = f"infradesktopd@{username}.service"
    state = Path("/var/lib") / f"infradesktop-{username}"
    sources = databases(state)
    if not sources:
        raise RuntimeError("nenhum banco existente da instância instalada")
    version = (ROOT / "VERSION").read_text().strip()
    package = ROOT / "build" / f"infradesktop_{version}_amd64.deb"
    target = Path(tempfile.mkdtemp(prefix="install-test-", dir=ROOT / "build"))
    print(f"Evidência da instalação: {target}", flush=True)
    make_backups(sources, state, target / "databases")
    since = datetime.datetime.now(datetime.timezone.utc).isoformat(timespec="seconds")
    run("sudo", "-n", "dpkg", "-i", str(package))
    run("sudo", "-n", "systemctl", "daemon-reload")
    run("sudo", "-n", "systemctl", "restart", service)
    verify_binaries()
    wait_for_daemon(service)
    verify_installed_state(sources, state, target / "databases")
    run(BINARIES["infranet-inspect"], "smoke", "--since", since, "--output", str(target / "smoke.json"))


if __name__ == "__main__":
    try:
        main()
    except (OSError, RuntimeError, sqlite3.Error, subprocess.CalledProcessError) as err:
        sys.exit(str(err))
