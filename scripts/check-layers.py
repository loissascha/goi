"""Run opt-in integration checks on a private display and session bus."""
import os
from pathlib import Path
import signal
import subprocess
import sys
import tempfile
import time


def check(target):
    with tempfile.TemporaryDirectory() as root:
        env = dict(PATH=os.environ["PATH"], HOME=root, XDG_RUNTIME_DIR=root,
                   XDG_CONFIG_HOME=root, XDG_CACHE_HOME=root, XDG_DATA_HOME=root,
                   WLR_HEADLESS_OUTPUTS="2", WLR_RENDERER="pixman",
                   LIBGL_ALWAYS_SOFTWARE="1", GOI_LAYER_TEST="1")
        if target == "kwin":
            cmd = ["kwin_wayland", "--virtual", "--output-count", "2",
                   "--socket", "wayland-0"]
            env["GOI_LAYER_POPUPS"] = "1"
        else:
            cmd = [str(Path(target).resolve()), "-backend", "headless",
                   "-no-shell", "-no-xwayland"]
        binary = root + "/layer.test"
        subprocess.run(["go", "test", "-race", "-c", "-o", binary, "./layer"], check=True)
        log = tempfile.TemporaryFile(dir=root)
        proc = subprocess.Popen(["dbus-run-session", "--", *cmd], cwd=root,
                                env=env, start_new_session=True, stderr=log)
        try:
            for _ in range(150):
                sockets = [p for p in Path(root).glob("wayland-*") if p.is_socket()]
                if sockets:
                    break
                if proc.poll() is not None:
                    raise RuntimeError("compositor exited")
                time.sleep(.05)
            if len(sockets) != 1:
                raise RuntimeError("expected exactly one private socket")
            env["WAYLAND_DISPLAY"] = sockets[0].name
            subprocess.run([binary, "-test.v", "-test.timeout=35s",
                            "-test.run=^TestLiveLayers$"], env=env, cwd=root,
                           check=True, timeout=40)
        except Exception:
            log.seek(0)
            print(log.read().decode(errors="replace")[-1200:], file=sys.stderr)
            raise
        finally:
            if proc.poll() is None:
                os.killpg(proc.pid, signal.SIGTERM)
                proc.wait(timeout=5)
            log.close()


if __name__ == "__main__":
    check(sys.argv[1] if len(sys.argv) > 1 else "kwin")
