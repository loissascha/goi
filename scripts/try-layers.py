"""Try Goi desktop surfaces inside nested KWin, Sway or Goi WM.

Run from the repository root. --check drives Sway in a newly started Xvfb.
Interactive mode connects the nested compositor to the parent via an
absolute socket; clients receive only the private runtime and socket.
"""
import argparse
import contextlib
import os
from pathlib import Path
import signal
import subprocess
import tempfile
import time


@contextlib.contextmanager
def launch(args, **kwargs):
    p = subprocess.Popen(args, start_new_session=True, **kwargs)
    try:
        yield p
    finally:
        if p.poll() is None:
            os.killpg(p.pid, signal.SIGTERM)
            try:
                p.wait(timeout=4)
            except subprocess.TimeoutExpired:
                os.killpg(p.pid, signal.SIGKILL)
                p.wait()


def exercise(name, proc, display, runtime):
    from Xlib import X, XK
    from Xlib.ext import xtest
    from PIL import Image

    time.sleep(.65)
    root = display.screen().root
    window = next(w for w in root.query_tree().children
                  if w.get_geometry().width >= 640 and w.get_attributes().map_state == X.IsViewable)
    width, height = window.get_geometry().width, window.get_geometry().height
    window.set_input_focus(X.RevertToParent, X.CurrentTime)
    pos = root.translate_coords(window, 0, 0)

    def click(x, y):
        xtest.fake_input(display, X.MotionNotify, x=pos.x+x, y=pos.y+y)
        display.sync()
        time.sleep(.06)
        for action in (X.ButtonPress, X.ButtonRelease):
            xtest.fake_input(display, action, 1)
            display.sync()
            time.sleep(.06)

    def key(symbol):
        code = display.keysym_to_keycode(XK.string_to_keysym(symbol))
        for action in (X.KeyPress, X.KeyRelease):
            xtest.fake_input(display, action, code)
            display.sync()
            time.sleep(.06)

    def frame():
        time.sleep(.18)
        raw = window.get_image(0, 0, width, height, X.ZPixmap, 0xffffffff)
        return Image.frombytes("RGB", (width, height), raw.data, "raw", "BGRX")

    if proc.poll() is not None:
        raise RuntimeError(f"{name} exited before input")
    ticks = lambda: sum(map(int, Path(f"/proc/{proc.pid}/stat").read_text().split()[13:15]))
    start = ticks()
    time.sleep(.5)
    rss = int(Path(f"/proc/{proc.pid}/statm").read_text().split()[1]) * os.sysconf("SC_PAGE_SIZE")
    print(name, "idle CPU ticks/0.5s:", ticks()-start, "RSS MiB:", round(rss/2**20, 1), flush=True)
    try:
        if name == "regions":
            for dx in (-90, 0, 0, -90):
                click(width//2+dx, height//2)
        elif name == "launcher":
            key("e")
            key("Down")
            key("Return")
        elif name == "dock":
            before = frame()
            assert before.getpixel((width//2-141, height-75)) == before.getpixel((1, 1)), "corner alpha"
            assert before.getpixel((width//2, height-62)) != before.getpixel((1, 1)), "dock fill"
            click(width//2-52, height-39)
            assert before.tobytes() != frame().tobytes(), "dock selection"
            click(width//2+103, height-39)
        elif name == "popover":
            box = (width-284, 56, width-34, 222)
            before = frame().crop(box).tobytes()
            for dismiss in ("outside", "escape", "done"):
                click(width-182, 20)
                assert before != frame().crop(box).tobytes(), "popup did not appear"
                if dismiss == "outside":
                    click(140, 400)
                elif dismiss == "escape":
                    key("Escape")
                else:
                    click(width-182, 188)
                assert before == frame().crop(box).tobytes(), "dismiss " + dismiss
            click(width-39, 20)
        else:
            before = frame()
            if name == "panel":
                directory = Path(runtime)/"goi"
                (directory/"themes").mkdir(parents=True, exist_ok=True)
                (directory/"themes"/"live.toml").write_text('[colors]\nbackground="#123456"\n')
                config = directory/"appearance.toml"
                config.write_text('theme="live"\n')
                assert frame().getpixel((1, 1)) == (18, 52, 86), "live theme change"
                config.unlink()
                before = frame()
            click(45 if name == "panel" else width-204, 20)
            assert before.tobytes() != frame().tobytes(), "panel interaction"
            click(width-53, 20)
        proc.wait(timeout=3)
        if proc.returncode:
            raise RuntimeError(f"{name} exited with {proc.returncode}")
        if name == "launcher":
            assert proc.stdout.readline().strip() == b"Selected: Editor", "launcher filtering"
    except Exception:
        print("private test screenshot colors:", frame().getcolors(65536) and
              sorted(frame().getcolors(65536), reverse=True)[:5])
        raise


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    examples = ["panel", "dock", "multimonitor", "launcher", "popover"]
    parser.add_argument("--check", action="store_true")
    parser.add_argument("--renderer", choices=["software", "gles"], default="software")
    parser.add_argument("--wm", help="absolute path to Goi WM for manual testing")
    parser.add_argument("--sway", action="store_true", help="use nested Sway for manual testing")
    parser.add_argument("examples", nargs="*")
    args = parser.parse_args()
    names = args.examples or examples
    if args.sway and (args.check or args.wm):
        parser.error("--sway is a standalone manual mode")
    if not set(names) <= set(examples) or (args.check and args.wm):
        parser.error("Choose panel, dock, multimonitor, launcher or popover. --check requires Sway.")
    with tempfile.TemporaryDirectory() as root, contextlib.ExitStack() as stack:
        subprocess.run(["go", "build", "-o", root + "/", *["./examples/layer-"+n for n in names]],
                       env=dict(os.environ, CGO_ENABLED="0"), check=True)
        env = dict(PATH=os.environ["PATH"], HOME=root, XDG_RUNTIME_DIR=root,
                   XDG_CONFIG_HOME=root, XDG_CACHE_HOME=root, XDG_DATA_HOME=root)
        flags = ["kwin_wayland", "--no-lockscreen", "--no-global-shortcuts", "--no-kactivities",
                 "--width", "1024", "--height", "768", "--socket", "wayland-0"]
        if args.check:
            from Xlib.display import Display
            subprocess.run(["go", "test", "-c", "-o", root+"/regions", "./layer"],
                           env=dict(os.environ, CGO_ENABLED="0"), check=True)
            x = stack.enter_context(launch(["Xvfb", "-displayfd", "1", "-nolisten", "tcp",
                                            "-screen", "0", "1600x1000x24"], stdout=subprocess.PIPE, env=env))
            number = x.stdout.readline().strip()
            if not number.isdigit():
                raise RuntimeError("Failed to start isolated X server")
            display = ":" + number.decode()
            connection = Display(display)
            stack.callback(connection.close)
            env.update(LIBGL_ALWAYS_SOFTWARE="1", DISPLAY=display,
                       WLR_BACKENDS="x11", WLR_RENDERER="pixman")
            config = Path(root)/"sway.conf"
            config.write_text("xwayland disable\n")
            flags = ["sway", "-c", str(config)]
        else:
            parent = Path(os.environ["XDG_RUNTIME_DIR"]) / os.environ["WAYLAND_DISPLAY"]
            if not parent.is_absolute() or not parent.is_socket():
                parser.error("Run inside a Wayland session")
            flags += ["--wayland-display", str(parent)]
            if "multimonitor" in names:
                flags += ["--output-count", "2"]
        host = env.copy()
        if args.sway:
            config = Path(root)/"sway.conf"
            config.write_text("xwayland disable\n")
            flags = ["sway", "-c", str(config)]
            host.update(WAYLAND_DISPLAY=str(parent), WLR_BACKENDS="wayland",
                        WLR_RENDERER="pixman", WLR_WL_OUTPUTS="2" if "multimonitor" in names else "1")
        if args.wm:
            flags = [str(Path(args.wm).resolve()), "-backend", "wayland", "-no-shell", "-no-xwayland"]
            host.update(WAYLAND_DISPLAY=str(parent), WLR_WL_OUTPUTS="2" if "multimonitor" in names else "1")
        wm = stack.enter_context(launch(["dbus-run-session", "--", *flags], env=host, cwd=root))
        for _ in range(150):
            if wm.poll() is not None:
                raise RuntimeError("Nested compositor exited")
            sockets = [p for p in Path(root).glob("wayland-*") if p.is_socket()]
            if len(sockets) == 1:
                break
            time.sleep(.05)
        else:
            raise RuntimeError("No private Wayland display")
        env["WAYLAND_DISPLAY"] = sockets[0].name
        env.pop("DISPLAY", None)
        if args.check:
            time.sleep(.5)
            if wm.poll() is not None:
                raise RuntimeError(f"Sway exited {wm.returncode}")
        for name in names:
            print("Opening", name, flush=True)
            with launch([root+"/layer-"+name, "-renderer", args.renderer], env=env, cwd=root,
                        stdout=subprocess.PIPE if args.check else None) as proc:
                if args.check:
                    exercise(name, proc, connection, root)
                elif proc.wait():
                    raise RuntimeError("Example failed: " + name)
        if args.check:
            with launch([root+"/regions", "-test.run=^TestLiveRegions$"], cwd=root,
                        env=dict(env, GOI_LAYER_REGIONS="1", GOI_LAYER_RENDERER=args.renderer)) as proc:
                exercise("regions", proc, connection, root)


if __name__ == "__main__":
    main()
