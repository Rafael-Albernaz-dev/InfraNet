# InfraNet

Local desktop workspace for ISP technicians, independent from Atlas. Ubuntu 24.04 amd64, Go/Wails and React/TypeScript. The product version is recorded in `VERSION`. An independent daemon (`infradesktopd`) owns the real local account, offline recovery, isolated company databases, the encrypted credential vault and every SSH/ICMP access; the desktop window only talks to it over a local IPC socket.

Current capabilities:

- **Account and access:** single local account, offline recovery code, per-company branding and themes. "Lembrar" is checked by default and the remembered login lasts until an explicit logout; changing the password keeps other open windows and the remembered login. Logout revokes everything.
- **Inventory:** companies, equipment with Block and groups, spreadsheet import, reusable encrypted read credentials, explicit first host-key acceptance. The equipment list hides CPEs by default ("Ocultar CPEs", remembered per account); hidden CPEs keep being collected and open from AP › Clients or from the PPPoE session.
- **Live collection:** credential-free ICMP ping every 10 s and SSH metrics every 60 s (valid for 180 s). A device becomes OFFLINE after three missed replies while another device still responds; if the network or probe is unavailable, reachability stays unknown. Continuous history of outages, reboots and firmware/name changes.
- **PPPoE concentrator (RouterOS v6/v7):** sessions, servers, secrets, profiles, L2TP secrets, per-login PPP log, session ping with latency and loss, and live tabs for RADIUS, addresses, pools, routes, DNS, services, resources, extended health (every sensor, fans, power supplies, SFP), RouterBOARD, licence, clock/NTP, users, groups and SSH keys, interfaces/ports/switch/bridge, firewall with live counters, address lists with search, DHCP and what uses the CPU. Screens refresh on their own while open (values ≤ 2 s, lists ≤ 10 s) within a measured CPU budget on the router.
- **Radio AP/CPE:** readings with automatic PPPoE-to-AP/CPE linking; clicking a client login on the AP opens its PPPoE session.
- **Workspace:** tabs restored per company, back/forward with Alt+←/→, a right-click menu on every table row with a destination, and native secondary windows (screen only, up to 6, closed when the company changes). Devices gain a local note, a maintenance window that cascades down the chain and keeps outages out of the drop counts, and a trash that stops collection and purges the record after 30 days while keeping history.
- **Terminal and ping:** interactive SSH console authenticated with the vault credential, free commands for the technician with per-device history, and ping as a live console; both open in their own native window from the context menu, and closing the window ends the session.
- **Configuration history:** encrypted backups with comparison.
- **Read-only inspector:** `infranet-inspect` (CLI) and `infranet-inspect-mcp` (MCP server over stdio, read-only tools) query the running daemon with the remembered login, for diagnostics by a technician or an AI assistant. Agents may run read-only print commands on RouterOS (sensitive menus, export, `file=` and follow stay blocked); unmatched console lines leave a content-free receipt in Log and Events. They never change equipment.

Remote credentials require explicit local enrollment; readings remain subject to authorization and load gates. Real firmware compatibility and operational provisioning require their own field evidence.

## Name and technical identifiers

The visible product name is **InfraNet** (Fenda mark). Technical identifiers keep the original name so existing installations upgrade in place without losing account, database, vault or service: package `infradesktop`, binaries `infradesktop`/`infradesktopd`, unit `infradesktopd@.service`, polkit id `org.infradesktop.*`, Go module, data paths and IPC socket. A focused test pins these identifiers.

## Build and checks

Pinned tools: Go 1.27.3, Wails CLI v3.1.0 (`wails3`), Staticcheck v0.8.2, Node 24.16.0/npm 11.17.0. Required headers: GTK3/WebKitGTK4.1 (`-tags gtk3`), libwebp, GCC and pkg-config. Packaging uses Python3, dpkg-dev and systemd-analyze. Visual tests use the installed `/usr/bin/google-chrome` with Playwright1.64.1; native tests use Xvfb/xauth, Python GI/AT-SPI/GdkX11 and libXtst. Icon regeneration/check uses Pillow10.2.0. These tools are prepared explicitly; gates never install tools or browsers.

```bash
export PATH="$PWD/.tools/go1.27.3/go/bin:$PWD/.tools/bin:$PATH"
export GOTOOLCHAIN=local
go mod download
npm --prefix frontend ci
make ci
```

Push CI runs fast quality, lint, unit, staticcheck and Go checks (`make check-front quality` and `make check-go`); `-race` and packaging run on `workflow_dispatch` or locally via `make check` and `make ci-package`. Screen checks run locally via `make test-layout`. The pre-commit hook runs `make quality`, covering Go vet, Staticcheck, Prettier, ESLint, architecture boundaries and version consistency. Run `make assets` first if frontend assets are absent. Native desktop and human acceptance remain separate.

`make bindings` generates the narrow Wails v3 adapter; `make build` builds frontend assets before Go embed and creates `build/bin/infradesktop` and `build/bin/infradesktopd`. The `gtk3` tag is used on Ubuntu 24.04 for GTK3 + WebKit2GTK 4.1 and full AT-SPI compatibility. `npm ci` creates an ignored Go module boundary in node_modules, keeping npm-shipped Go samples outside product checks. Public build/runtime never depends on the private docs or agent workspace.

## Development

```bash
make run
```

This supervises only its own DEV daemon/window, without sudo or demo seeds. Durable state is `.local/bf01/state`, the Go client's remembered credential is `.local/bf01/client`, and each invocation gets a private directory under `.runtime/bf01`. Readiness requires the child UI to render its service status through AT-SPI; launch failures and unexpected exits propagate. Closing the DEV window stops these DEV children; data persists. The installed service has an independent lifecycle. Never reuse a test state as a human account.

Create the single account on first use. Passwords accept 8–128 Unicode characters, including spaces. Save the one-time recovery code offline; acknowledge it, then log in. Create/select a company and open the workspace. Remembered access resumes after reopening and daemon restart and does not expire; app logout revokes it durably. Recovery requires the offline code, rotates it, replaces the password and revokes previous sessions/grants. There is no default password or recovery by email. Losing both password and code does not promise account recovery.

`make test-integration` uses private temporary state and owned daemon processes. `make test-desktop` drives the optimized real Wails/GTK/WebKit binary on its own X11/Xvfb display, with real SQLite and an isolated technical account. `make test-layout` checks tokens/kit guardrails and compares the anchor scenes in both themes against their reference captures, writing artifacts to `build/layout/`. `make test-scroll` checks viewport reflow at `720×600` and `1440×900`, writing to `build/scroll/`. Neither test constitutes human acceptance, physical equipment support or proof of Linux boot/logout.

The isolated L04/L05 journey uses `make build test-part1-desktop`: the normal UI binary, a separate uninstalled daemon with an explicit test key, and an owned loopback SSH peer. It covers account/company selection, enrollment/acceptance, full reading, active/inactive edits without implicit SSH, dashboard and reopen at 720×600 in both themes. State/key stay together in its reported synthetic root; cleanup stops only owned children. `make test-production-vault` builds and proves the normal daemon ignores `INFRADESKTOP_DEV_VAULT_KEY`; `make test-vault-helper` checks provisioning logic without host operations; `make test-vault-read-race` schedules a permission race through the real provider with Go race detection. Packaging CI includes these gates.

## Package and installation

`make package` creates and inspects `build/infradesktop_<VERSION>_amd64.deb`: the app and daemon binaries, the read-only inspector and its MCP server, launcher, icons/licenses and a system service template. Dependencies come from the binaries plus explicit systemd and python3 for the provisioning helper; the unit is checked using systemd-analyze. No maintainer script enables a service. Installation requires administrator authorization in the local terminal:

```bash
sudo dpkg -i "./build/infradesktop_$(cat VERSION)_amd64.deb"
sudo /usr/lib/infradesktop/provision-technician "$(id -un)"
gtk-launch infradesktop
```

The provisioner validates an existing canonical non-root Unix account. For technician `tech`, the service is `infradesktopd@tech.service`, runtime `/run/infradesktop-tech` (0700), durable state `/var/lib/infradesktop-tech` (0700), SQLite0600. The client credential defaults to `~/.local/state/infradesktop/remembered` (0600; directory0700). The daemon receives only `CAP_NET_RAW` in both `CapabilityBoundingSet` and `AmbientCapabilities` for ICMP, without a sysctl change. The daemon rejects root; ProtectHome/ProtectSystem remain enabled and systemd grants writes only to its private runtime/state. The installed launcher needs neither environment overrides nor a second terminal.

Restart only the selected InfraNet instance. Package preparation is not proof of installation; check actual package/service status on the target. Linux reboot/logout require a separate human window. Remove only this product when rolling back; do not delete account data automatically:

```bash
sudo systemctl disable --now "infradesktopd@$(id -un).service"
sudo dpkg --remove infradesktop
```

## Security and limits

IPC uses an owner-only Unix endpoint, peer UID validation in both directions, strict versioned framing and a separate channel capability. Account authorization stays in the daemon. Argon2id uses a random16-byte salt,32-byte hash and persisted/validated m19456KiB/t2/p1 parameters; attempts are throttled durably and KDF concurrency is bounded. Passwords, grants and capabilities are never logged or stored by browser/localStorage. Only the legitimate password/recovery input and one-time code display transiently enter JS.

A remembered grant is random, distinct from an interactive session; SQLite stores only its digest. Remote passwords use AES-256-GCM envelopes and company data keys wrapped under an independent installation master. The production provider reads only a systemd runtime credential; absence/corruption leaves inventory usable and the vault unavailable. Explicit administrative provisioning uses `provision-vault` with a host-only encrypted credential and prepares a drop-in; it never reloads or restarts the service. Account recovery preserves the vault but cannot replace a lost host master. Filesystem/envelope controls do not defend against root or malicious same-UID processes. Existing unsafe/stale endpoints fail closed. After an unclean DEV crash, inspect exact ownership before removing any stale resource; do not delete a human database to recover.

Remote CI, clean Ubuntu, Linux boot/logout, native Wayland and4GB hardware acceptance require their own evidence. No product license has been selected; bundled third-party notices are under `packaging/linux/licenses` and `frontend/public/fonts`.

PPPoE adds active-session reads, duplicates/filter/order/page/detail, one current reading and protected references per concentrator, conservative local comparison and a sanitized JSON export through the native picker. Incomplete/limited work preserves the previous good reading. The UI and daemon must share the same IPC revision; frames remain64KiB and SSH jobs512KiB. The existing shared2048 durable-operation policy is preserved. PPPoE diagnostics, live traffic, concentrator monitoring and radio AP/CPE reads are implemented; compatibility and operational acceptance still require their own field evidence.

The isolated A journey uses the binaries from `make package part1-harness`, then `dbus-run-session -- xvfb-run -a -s "-screen 0 2000x1700x24 -nolisten tcp" python3 scripts/desktop/test-l06-desktop.py`. It creates only owned synthetic account/company/SQLite/vault/SSH roots, tests both themes at720×600 including physical controls, native picker and real process reopen, and closes its children. The `l06measure` Go build tag enables the real IPC/SQLite/SSH workload meter in `internal/adapters/ipc/pppoe_measure_test.go`; results include rejected loads and do not claim50k-session or4GB support. None of these commands installs, publishes or homologates firmware.
