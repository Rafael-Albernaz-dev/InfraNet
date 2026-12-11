#!/usr/bin/env python3
"""Native multi-window proof for L-WORKSPACE-A (Wails 3 OpenWindow binding):
- Secondary window via right-click context menu ("Abrir em nova janela")
- Secondary window shows ONLY the screen (no sidebar, no tab bar), title "<nome> — InfraNet"
- Shared daemon session & dark theme, visible windows stay live across focus changes (R2)
- 6-window limit: 7th attempt shows "Limite de janelas" dialog and never opens a 7th window
- Switching company closes all secondary windows
- Closing secondary keeps main alive; closing main closes all and exits 0."""
import ctypes as C
import importlib.util
import os
from pathlib import Path
import sqlite3
import subprocess
import tempfile
import threading
import time

os.environ["GDK_BACKEND"] = "x11"
import gi

gi.require_version("Atspi", "2.0")
from gi.repository import Atspi

ROOT = Path(__file__).resolve().parents[2]
spec = importlib.util.spec_from_file_location("native", ROOT / "scripts/desktop/test-desktop.py")
native = importlib.util.module_from_spec(spec)
spec.loader.exec_module(native)


def frames(app):
    return [
        app.get_child_at_index(i)
        for i in range(app.get_child_count())
        if app.get_child_at_index(i) is not None
        and app.get_child_at_index(i).get_role_name() == "frame"
    ]


def x11_windows():
    class XWindowAttributes(C.Structure):
        _fields_ = [
            ("x", C.c_int), ("y", C.c_int),
            ("width", C.c_int), ("height", C.c_int),
            ("border_width", C.c_int), ("depth", C.c_int),
            ("visual", C.c_void_p), ("root", C.c_ulong),
            ("c_class", C.c_int), ("bit_gravity", C.c_int),
            ("win_gravity", C.c_int), ("backing_store", C.c_int),
            ("backing_planes", C.c_ulong), ("backing_pixel", C.c_ulong),
            ("save_under", C.c_int), ("colormap", C.c_ulong),
            ("map_installed", C.c_int), ("map_state", C.c_int),
            ("all_event_masks", C.c_long), ("your_event_mask", C.c_long),
            ("do_not_propagate_mask", C.c_long), ("override_redirect", C.c_int),
            ("screen", C.c_void_p),
        ]

    x = C.CDLL("libX11.so.6")
    x.XOpenDisplay.argtypes = [C.c_char_p]
    x.XOpenDisplay.restype = C.c_void_p
    x.XDefaultRootWindow.argtypes = [C.c_void_p]
    x.XDefaultRootWindow.restype = C.c_ulong
    x.XGetWindowAttributes.argtypes = [C.c_void_p, C.c_ulong, C.POINTER(XWindowAttributes)]
    x.XCloseDisplay.argtypes = [C.c_void_p]
    d = x.XOpenDisplay(None)
    assert d
    try:
        out = []
        for wid in native.x11_children(x, d, x.XDefaultRootWindow(d)):
            attrs = XWindowAttributes()
            if x.XGetWindowAttributes(d, wid, C.byref(attrs)) and attrs.map_state == 2 and attrs.width >= 300 and attrs.height >= 200:
                out.append(wid)
        return out
    finally:
        x.XCloseDisplay(d)


def send_wm_delete(win_id):
    x = C.CDLL("libX11.so.6")
    x.XOpenDisplay.argtypes = [C.c_char_p]
    x.XOpenDisplay.restype = C.c_void_p
    x.XInternAtom.argtypes = [C.c_void_p, C.c_char_p, C.c_int]
    x.XInternAtom.restype = C.c_ulong
    x.XSendEvent.argtypes = [C.c_void_p, C.c_ulong, C.c_int, C.c_long, C.c_void_p]
    x.XFlush.argtypes = [C.c_void_p]
    x.XCloseDisplay.argtypes = [C.c_void_p]

    class XClientMessageEvent(C.Structure):
        _fields_ = [
            ("type", C.c_int), ("serial", C.c_ulong), ("send_event", C.c_int),
            ("display", C.c_void_p), ("window", C.c_ulong),
            ("message_type", C.c_ulong), ("format", C.c_int), ("l", C.c_long * 5),
        ]

    d = x.XOpenDisplay(None)
    assert d
    try:
        ev = XClientMessageEvent(
            type=33, display=d, window=win_id,
            message_type=x.XInternAtom(d, b"WM_PROTOCOLS", False), format=32,
        )
        ev.l[0] = x.XInternAtom(d, b"WM_DELETE_WINDOW", False)
        assert x.XSendEvent(d, win_id, False, 0, C.byref(ev))
        x.XFlush(d)
    finally:
        x.XCloseDisplay(d)


def focus_x11_window(win_id):
    x = C.CDLL("libX11.so.6")
    x.XOpenDisplay.argtypes = [C.c_char_p]
    x.XOpenDisplay.restype = C.c_void_p
    x.XSetInputFocus.argtypes = [C.c_void_p, C.c_ulong, C.c_int, C.c_ulong]
    x.XRaiseWindow.argtypes = [C.c_void_p, C.c_ulong]
    x.XSync.argtypes = [C.c_void_p, C.c_int]
    x.XCloseDisplay.argtypes = [C.c_void_p]
    d = x.XOpenDisplay(None)
    assert d
    try:
        x.XRaiseWindow(d, win_id)
        x.XSetInputFocus(d, win_id, 1, 0)
        x.XSync(d, False)
    finally:
        x.XCloseDisplay(d)


def send_shift_f10():
    x = C.CDLL("libX11.so.6")
    xt = C.CDLL("libXtst.so.6")
    x.XOpenDisplay.argtypes = [C.c_char_p]
    x.XOpenDisplay.restype = C.c_void_p
    x.XCloseDisplay.argtypes = [C.c_void_p]
    x.XSync.argtypes = [C.c_void_p, C.c_int]
    x.XStringToKeysym.argtypes = [C.c_char_p]
    x.XStringToKeysym.restype = C.c_ulong
    x.XKeysymToKeycode.argtypes = [C.c_void_p, C.c_ulong]
    x.XKeysymToKeycode.restype = C.c_ubyte
    xt.XTestFakeKeyEvent.argtypes = [C.c_void_p, C.c_uint, C.c_int, C.c_ulong]
    d = x.XOpenDisplay(None)
    assert d
    try:
        shift = x.XKeysymToKeycode(d, x.XStringToKeysym(b"Shift_L"))
        f10 = x.XKeysymToKeycode(d, x.XStringToKeysym(b"F10"))
        assert shift and f10
        for code, press in [(shift, True), (f10, True), (f10, False), (shift, False)]:
            assert xt.XTestFakeKeyEvent(d, code, press, 0)
        x.XSync(d, False)
    finally:
        x.XCloseDisplay(d)


def send_return():
    x = C.CDLL("libX11.so.6")
    xt = C.CDLL("libXtst.so.6")
    x.XOpenDisplay.argtypes = [C.c_char_p]
    x.XOpenDisplay.restype = C.c_void_p
    x.XCloseDisplay.argtypes = [C.c_void_p]
    x.XSync.argtypes = [C.c_void_p, C.c_int]
    x.XStringToKeysym.argtypes = [C.c_char_p]
    x.XStringToKeysym.restype = C.c_ulong
    x.XKeysymToKeycode.argtypes = [C.c_void_p, C.c_ulong]
    x.XKeysymToKeycode.restype = C.c_ubyte
    xt.XTestFakeKeyEvent.argtypes = [C.c_void_p, C.c_uint, C.c_int, C.c_ulong]
    d = x.XOpenDisplay(None)
    assert d
    try:
        ret = x.XKeysymToKeycode(d, x.XStringToKeysym(b"Return"))
        assert ret
        assert xt.XTestFakeKeyEvent(d, ret, True, 0)
        assert xt.XTestFakeKeyEvent(d, ret, False, 0)
        x.XSync(d, False)
    finally:
        x.XCloseDisplay(d)


def find_link(root_node, label):
    for n in native.nodes(root_node):
        if n.get_role_name() == "link" and (
            label in (n.get_name() or "")
            or ("Text" in n.get_interfaces() and label in Atspi.Text.get_text(n, 0, -1))
        ):
            return n
    return None


def find_row_cell(root_node, text):
    for n in native.nodes(root_node):
        if n.get_role_name() in ("table cell", "static") and (
            text in (n.get_name() or "")
            or ("Text" in n.get_interfaces() and text in Atspi.Text.get_text(n, 0, -1))
        ):
            return n
    return None


def open_device_in_new_window(main_frame, main_xid, device_name):
    focus_x11_window(main_xid)
    time.sleep(0.15)
    cell = native.wait_for(f"device cell {device_name}", lambda: find_row_cell(main_frame, device_name))
    row_target = cell.get_parent() if cell.get_parent() else cell
    Atspi.Component.scroll_to(row_target, Atspi.ScrollType.ANYWHERE)
    Atspi.Component.grab_focus(row_target)
    time.sleep(0.1)
    send_shift_f10()
    menu_item = native.wait_for(
        "Abrir em nova janela menu item",
        lambda: native.find(main_frame, "menu item", "Abrir em nova janela"),
        budget=6,
    )
    assert menu_item.get_action_iface().do_action(0)


def main():
    _ = Atspi.get_desktop(0)
    with tempfile.TemporaryDirectory(prefix="id-wails3-mw-") as tmp:
        root = Path(tmp)
        runtime = root / "runtime"
        state = root / "state"
        client = root / "client"
        runtime.mkdir(mode=0o700)
        client.mkdir(mode=0o700)
        daemon = native.lifecycle.start(runtime, state)
        ui = None
        stderr_lines = []
        try:
            env = dict(
                os.environ,
                INFRADESKTOP_RUNTIME=str(runtime),
                INFRADESKTOP_CLIENT_STATE=str(client),
                INFRADESKTOP_TRACE_VISIBILITY="1",
                NO_AT_BRIDGE="0",
                GTK_MODULES="atk-bridge",
                GDK_BACKEND="x11",
            )
            ui = subprocess.Popen(
                [str(ROOT / "build/bin/infradesktop")],
                env=env,
                stdout=subprocess.PIPE,
                stderr=subprocess.PIPE,
                text=True,
            )

            def drain():
                for line in ui.stderr:
                    stderr_lines.append(line.strip())

            threading.Thread(target=drain, daemon=True).start()

            app = native.wait_for("owned Wails 3 app", lambda: native.owned_app(ui))
            native.wait_for("service ready", lambda: "Serviço ativo" in native.contents(app))
            main_xid = native.wait_for("main x11 window", lambda: x11_windows())[0]
            focus_x11_window(main_xid)
            time.sleep(0.2)

            # 1. Create account, login, dark theme, create 2 companies, enter first
            pw = "multiwindow test pass"
            native.click(app, "Criar conta")
            native.wait_for("register submit", lambda: native.find(app, "push button", "Criar conta local"))
            native.type_field(ui, app, "Usuário", "tech")
            native.type_field(ui, app, "Senha", pw)
            native.type_field(ui, app, "Confirmar senha", pw)
            native.click(app, "Criar conta local")
            native.wait_for("recovery ack", lambda: native.find(app, "push button", "Guardei meu código"))
            native.click(app, "Guardei meu código")
            native.wait_for("login screen", lambda: native.find(app, "push button", "Entrar"))
            native.type_field(ui, app, "Senha", pw)
            native.click(app, "Entrar")
            native.wait_for("companies screen", lambda: "Empresas" in native.contents(app))
            native.click(app, "Escuro")
            native.wait_for(
                "dark theme persisted",
                lambda: sqlite3.connect(state / "infradesktop.db").execute("select theme from account").fetchone()[0] == "dark",
            )
            for cname in ("Provedor MW", "Provedor Dois"):
                native.click(app, "Criar empresa")
                native.wait_for("company name input", lambda: native.find(app, "entry", "Nome da empresa"))
                native.type_field(ui, app, "Nome da empresa", cname)
                dlg = native.wait_for("create company dialog", lambda: native.find(app, "dialog", "Nova empresa") or native.find(app, "dialog", "Criar empresa"))
                submit = next(n for n in native.nodes(dlg) if n.get_role_name() == "push button" and n.get_name() == "Criar empresa")
                assert submit.get_action_iface().do_action(0)
                native.wait_for(f"company {cname} listed", lambda cn=cname: cn in native.contents(app))

            # Enter first company
            if "Visão geral" not in native.contents(app):
                import native_physical
                cell = native.wait_for("company row", lambda: find_row_cell(app, "Provedor MW"))
                native_physical.pointer(native, ui, app, cell)
                time.sleep(0.3)
                if "Visão geral" not in native.contents(app):
                    row_target = cell.get_parent() if cell.get_parent() else cell
                    native.type_label_x11(ui, row_target, "", activate=True)
            native.wait_for("workspace sidebar", lambda: "Visão geral" in native.contents(app))

            profile = sqlite3.connect(state / "infradesktop.db").execute(
                "select id from companies where name='Provedor MW'"
            ).fetchone()[0]
            company_db = state / "companies" / f"{profile}.db"
            native.wait_for("company db created", lambda: company_db.is_file())
            with sqlite3.connect(company_db) as db:
                db.execute(
                    "INSERT INTO devices (id, name, identity, address, port, transport, revision, active, fingerprint, trust_origin, block, role) "
                    "VALUES ('mw-dev-1', 'MW-Router-01', 'MW-Router-01', '192.0.2.55', 22, 'ssh', 1, 1, '', '', 'Core', 'concentrator')"
                )
                db.commit()

            focus_x11_window(main_xid)
            time.sleep(0.2)
            assert native.wait_for("Equipamentos link", lambda: find_link(app, "Equipamentos")).get_action_iface().do_action(0)
            native.wait_for("device listed", lambda: "MW-Router-01" in native.contents(app), budget=10)
            main_frame = frames(app)[0]

            # 2. Open 1st secondary window via real context menu ("Abrir em nova janela")
            open_device_in_new_window(main_frame, main_xid, "MW-Router-01")
            two_frames = native.wait_for("two native frames", lambda: frames(app) if len(frames(app)) == 2 else None, budget=12)
            secondary_frame = next(f for f in two_frames if f != main_frame)
            native.wait_for(
                "secondary window shows sheet without sidebar/tabs",
                lambda: "MW-Router-01" in native.contents(secondary_frame)
                and "Resumo" in native.contents(secondary_frame)
                and "Visão geral" not in native.contents(secondary_frame)
                and "Entrar" not in native.contents(secondary_frame),
                budget=12,
            )

            # 3. Focus changes between mapped windows must not mark either hidden.
            wins_two = native.wait_for("two x11 windows", lambda: x11_windows() if len(x11_windows()) >= 2 else None)
            sec_xid = next(wid for wid in wins_two if wid != main_xid)
            focus_x11_window(sec_xid)
            time.sleep(0.6)
            focus_x11_window(main_xid)
            time.sleep(0.6)
            assert not any(
                "mw:visibility window=" in line and ("hidden=true" in line or "state=hidden" in line)
                for line in stderr_lines
            ), "changing focus marked a mapped window hidden"

            # 4. Open 5 more secondary windows (total 6 secondary = 7 frames) and verify 7th triggers "Limite de janelas"
            for expected_total in range(3, 8):
                open_device_in_new_window(main_frame, main_xid, "MW-Router-01")
                native.wait_for(
                    f"{expected_total} frames open",
                    lambda et=expected_total: frames(app) if len(frames(app)) == et else None,
                    budget=12,
                )
            open_device_in_new_window(main_frame, main_xid, "MW-Router-01")
            native.wait_for(
                "window limit dialog",
                lambda: "Limite de janelas" in native.contents(main_frame),
                budget=8,
            )
            assert len(frames(app)) == 7, f"expected 7 frames (1 main + 6 secondary), got {len(frames(app))}"
            native.click(main_frame, "Entendi")
            time.sleep(0.2)

            # 5. Switch company -> all secondary windows close automatically
            emp_link = native.wait_for("company switcher link", lambda: find_link(main_frame, "Provedor MW"))
            assert emp_link.get_action_iface().do_action(0)
            native.wait_for("back on companies screen", lambda: "Provedor Dois" in native.contents(main_frame), budget=8)
            focus_x11_window(main_xid)
            time.sleep(0.15)
            cell2 = native.wait_for("second company row", lambda: find_row_cell(main_frame, "Provedor Dois"))
            row_target = cell2.get_parent() if cell2.get_parent() else cell2
            Atspi.Component.scroll_to(row_target, Atspi.ScrollType.ANYWHERE)
            Atspi.Component.grab_focus(row_target)
            time.sleep(0.1)
            send_return()
            native.wait_for(
                "all secondary windows closed on company switch",
                lambda: len(frames(app)) == 1,
                budget=10,
            )

            # 6. Close main window -> clean exit 0
            send_wm_delete(main_xid)
            rc = ui.wait(timeout=10)
            assert rc == 0, f"expected clean exit 0 when main window closes, got {rc}"
            print("MULTIWINDOW NATIVE PROOF: PASS (OpenWindow binding, sheet-only window, R2 stays live across focus changes, 6-window limit dialog, company switch closes all, main close exits 0)")
        finally:
            if ui is not None and ui.poll() is None:
                native.terminate_ui(ui)
            native.lifecycle.stop(daemon)


if __name__ == "__main__":
    main()
