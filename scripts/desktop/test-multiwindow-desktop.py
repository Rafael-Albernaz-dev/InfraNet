#!/usr/bin/env python3
"""Native multi-window proof for Wails 3: second window for equipment sheet,
shared daemon session & theme, focus-based visibility pause (R2), and close semantics."""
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


def send_ctrl_shift_n():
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
        ctrl = x.XKeysymToKeycode(d, x.XStringToKeysym(b"Control_L"))
        shift = x.XKeysymToKeycode(d, x.XStringToKeysym(b"Shift_L"))
        n_key = x.XKeysymToKeycode(d, x.XStringToKeysym(b"N"))
        assert ctrl and shift and n_key
        for code, press in [
            (ctrl, True),
            (shift, True),
            (n_key, True),
            (n_key, False),
            (shift, False),
            (ctrl, False),
        ]:
            assert xt.XTestFakeKeyEvent(d, code, press, 0)
        x.XSync(d, False)
    finally:
        x.XCloseDisplay(d)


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
            ("type", C.c_int),
            ("serial", C.c_ulong),
            ("send_event", C.c_int),
            ("display", C.c_void_p),
            ("window", C.c_ulong),
            ("message_type", C.c_ulong),
            ("format", C.c_int),
            ("l", C.c_long * 5),
        ]

    d = x.XOpenDisplay(None)
    assert d
    try:
        ev = XClientMessageEvent(
            type=33,
            display=d,
            window=win_id,
            message_type=x.XInternAtom(d, b"WM_PROTOCOLS", False),
            format=32,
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
                INFRADESKTOP_DEV_MULTIWINDOW="1",
                INFRADESKTOP_DEV_MULTIWINDOW_DEVICE="MW-Router-01",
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

            reader = threading.Thread(target=drain, daemon=True)
            reader.start()

            app = native.wait_for("owned Wails 3 app", lambda: native.owned_app(ui))
            native.wait_for("service ready", lambda: "Serviço ativo" in native.contents(app))
            wins_init = native.wait_for("main x11 window", lambda: x11_windows())
            main_xid = wins_init[0]
            focus_x11_window(main_xid)
            time.sleep(0.2)

            # 1. Create account, acknowledge recovery, login with Remember, switch to dark, create & open company
            pw = "multiwindow test pass"
            native.click(app, "Criar conta")
            native.wait_for("register submit button", lambda: native.find(app, "push button", "Criar conta local"))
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
            native.click(app, "Criar empresa")
            native.wait_for("company name input", lambda: native.find(app, "entry", "Nome da empresa"))
            native.type_field(ui, app, "Nome da empresa", "Provedor MW")
            # Submit button inside dialog
            dlg = native.wait_for("create company dialog", lambda: native.find(app, "dialog", "Nova empresa") or native.find(app, "dialog", "Criar empresa"))
            submit = next(n for n in native.nodes(dlg) if n.get_role_name() == "push button" and n.get_name() == "Criar empresa")
            assert submit.get_action_iface().do_action(0)
            native.wait_for("company listed", lambda: "Provedor MW" in native.contents(app))
            # Click the company row to enter it (pointer click on the cell/row)
            if "Visão geral" not in native.contents(app):
                import native_physical
                def find_company_node():
                    for n in native.nodes(app):
                        if n.get_role_name() not in ("table cell", "table row", "static", "paragraph"):
                            continue
                        if "Provedor MW" in (n.get_name() or ""):
                            return n
                        if "Text" in n.get_interfaces():
                            try:
                                if "Provedor MW" in Atspi.Text.get_text(n, 0, -1):
                                    return n
                            except Exception:
                                pass
                    return None
                row_cell = native.wait_for("company row", find_company_node)
                row_target = row_cell.get_parent() if row_cell.get_role_name() == "table cell" and row_cell.get_parent() else row_cell
                native_physical.pointer(native, ui, app, row_cell)
                time.sleep(0.3)
                if "Visão geral" not in native.contents(app):
                    native.type_label_x11(ui, row_target, "", activate=True)
            native.wait_for("workspace sidebar", lambda: "Visão geral" in native.contents(app))
            profile = sqlite3.connect(state / "infradesktop.db").execute("select id from companies").fetchone()[0]
            company_db = state / "companies" / f"{profile}.db"
            native.wait_for("company db created", lambda: company_db.is_file())
            with sqlite3.connect(company_db) as db:
                db.execute(
                    "INSERT INTO devices (id, name, identity, address, port, transport, revision, active, fingerprint, trust_origin, block, role) "
                    "VALUES ('mw-dev-1', 'MW-Router-01', 'MW-Router-01', '192.0.2.55', 22, 'ssh', 1, 1, '', '', 'Core', 'concentrator')"
                )
                db.commit()
            # Ensure main window has X11 focus (visibility=visible) before navigating
            focus_x11_window(main_xid)
            time.sleep(0.2)
            # Navigate Visão geral -> Equipamentos to force a fresh ListEquipment query
            def find_link(label):
                for n in native.nodes(app):
                    if n.get_role_name() == "link" and (
                        label in (n.get_name() or "")
                        or ("Text" in n.get_interfaces() and label in Atspi.Text.get_text(n, 0, -1))
                    ):
                        return n
                return None
            visao = native.wait_for("Visão geral link", lambda: find_link("Visão geral"))
            assert visao.get_action_iface().do_action(0)
            native.wait_for("overview heading", lambda: native.find(app, "heading", "Visão geral"))
            eq_node = native.wait_for("Equipamentos link", lambda: find_link("Equipamentos"))
            assert eq_node.get_action_iface().do_action(0)
            try:
                native.wait_for("device listed", lambda: "MW-Router-01" in native.contents(app), budget=10)
            except AssertionError:
                print("EQUIPAMENTOS CONTENTS TAIL:", repr(native.contents(app)[500:]))
                print("UI STDERR:", stderr_lines[-10:])
                print("DB DEVICES:", sqlite3.connect(company_db).execute("select id,name,role,active from devices").fetchall())
                raise

            # Trigger secondary window (dev multiwindow trigger)
            import signal
            os.kill(ui.pid, signal.SIGUSR2)

            # Assert 2 native windows in the same process (same PID)
            two_frames = native.wait_for(
                "two native frames",
                lambda: frames(app) if len(frames(app)) == 2 else None,
                budget=12,
            )
            secondary_frame = next(f for f in two_frames if "MW-Router-01" in (f.get_name() or ""))
            # Second window must NOT ask for password and must share the authenticated session
            native.wait_for(
                "second window authenticated without login",
                lambda: "Provedor MW" in native.contents(secondary_frame)
                and "Entrar" not in native.contents(secondary_frame),
                budget=12,
            )
            # Open the equipment sheet in the second window if not already open
            if "192.0.2.55" not in native.contents(secondary_frame):
                eq_sec = native.wait_for(
                    "second window Equipamentos link",
                    lambda: next(
                        (
                            n
                            for n in native.nodes(secondary_frame)
                            if n.get_role_name() == "link"
                            and (
                                "Equipamentos" in (n.get_name() or "")
                                or ("Text" in n.get_interfaces() and "Equipamentos" in Atspi.Text.get_text(n, 0, -1))
                            )
                        ),
                        None,
                    ),
                )
                assert eq_sec.get_action_iface().do_action(0)
                native.wait_for("second window device row", lambda: "MW-Router-01" in native.contents(secondary_frame))
                dev_cell = native.wait_for(
                    "second window device cell",
                    lambda: next(
                        (
                            n
                            for n in native.nodes(secondary_frame)
                            if n.get_role_name() in ("table cell", "static")
                            and (
                                "MW-Router-01" in (n.get_name() or "")
                                or ("Text" in n.get_interfaces() and "MW-Router-01" in Atspi.Text.get_text(n, 0, -1))
                            )
                        ),
                        None,
                    ),
                )
                wins_sec = native.wait_for(
                    "two x11 windows before open",
                    lambda: x11_windows() if len(x11_windows()) >= 2 else None,
                )
                sec_xid_pre = next(wid for wid in wins_sec if wid != main_xid)
                focus_x11_window(sec_xid_pre)
                time.sleep(0.25)
                row_target = dev_cell.get_parent() if dev_cell.get_parent() else dev_cell
                Atspi.Component.scroll_to(row_target, Atspi.ScrollType.ANYWHERE)
                Atspi.Component.grab_focus(row_target)
                time.sleep(0.1)
                x11 = C.CDLL("libX11.so.6")
                xt = C.CDLL("libXtst.so.6")
                x11.XOpenDisplay.argtypes = [C.c_char_p]
                x11.XOpenDisplay.restype = C.c_void_p
                x11.XCloseDisplay.argtypes = [C.c_void_p]
                x11.XSync.argtypes = [C.c_void_p, C.c_int]
                x11.XStringToKeysym.argtypes = [C.c_char_p]
                x11.XStringToKeysym.restype = C.c_ulong
                x11.XKeysymToKeycode.argtypes = [C.c_void_p, C.c_ulong]
                x11.XKeysymToKeycode.restype = C.c_ubyte
                xt.XTestFakeKeyEvent.argtypes = [C.c_void_p, C.c_uint, C.c_int, C.c_ulong]
                dpy = x11.XOpenDisplay(None)
                assert dpy
                try:
                    ret = x11.XKeysymToKeycode(dpy, x11.XStringToKeysym(b"Return"))
                    assert ret
                    xt.XTestFakeKeyEvent(dpy, ret, True, 0)
                    xt.XTestFakeKeyEvent(dpy, ret, False, 0)
                    x11.XSync(dpy, False)
                finally:
                    x11.XCloseDisplay(dpy)
            try:
                native.wait_for(
                    "second window shows equipment sheet",
                    lambda: "Ficha do equipamento" in native.contents(secondary_frame)
                    and "MW-Router-01" in native.contents(secondary_frame)
                    and "Resumo" in native.contents(secondary_frame)
                    and "Entrar" not in native.contents(secondary_frame),
                    budget=10,
                )
            except AssertionError:
                print("SHEET CONTENTS:", repr(native.contents(secondary_frame)[:600]))
                raise

            # Focus secondary, then focus main: verify WindowLostFocus -> visibility hidden trace (R2)
            wins_two = native.wait_for(
                "two x11 windows",
                lambda: x11_windows() if len(x11_windows()) >= 2 else None,
            )
            sec_xid = next(wid for wid in wins_two if wid != main_xid)
            focus_x11_window(sec_xid)
            time.sleep(0.3)
            focus_x11_window(main_xid)
            try:
                native.wait_for(
                    "unfocused window pauses live reads (visibility hidden)",
                    lambda: any("mw:visibility window=main state=hidden" in l for l in stderr_lines)
                    or any("mw:visibility window=equipment-1 state=hidden" in l for l in stderr_lines),
                    budget=8,
                )
            except AssertionError:
                print("STDERR LINES:", stderr_lines[-20:])
                raise

            # Closing secondary window must NOT close the app
            send_wm_delete(sec_xid)
            native.wait_for(
                "secondary closed, main stays open",
                lambda: len(frames(app)) == 1 and ui.poll() is None,
                budget=8,
            )
            assert "MW-Router-01" in native.contents(app)

            # Reopen secondary window, then close MAIN window -> ALL windows close & app exits 0
            os.kill(ui.pid, signal.SIGUSR2)
            native.wait_for("reopened secondary window", lambda: len(frames(app)) == 2, budget=12)
            send_wm_delete(main_xid)
            rc = ui.wait(timeout=10)
            assert rc == 0, f"expected clean exit 0 when main window closes, got {rc}"
            print("MULTIWINDOW NATIVE PROOF: PASS (2 windows, shared session, sheet open, R2 focus pause, secondary close keeps app alive, main close exits 0)")
        finally:
            if ui is not None and ui.poll() is None:
                native.terminate_ui(ui)
            native.lifecycle.stop(daemon)


if __name__ == "__main__":
    main()
