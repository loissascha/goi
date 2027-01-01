"""Run opt-in integration checks on a private display and session bus."""
import os
import json
from pathlib import Path
import signal
import subprocess
import sys
import tempfile
import time


def hotplug(env, root):
    sock, = Path(root).glob("sway-ipc*.sock")

    def command(*args):
        return subprocess.check_output(["swaymsg", "-s", str(sock), "-r", *args],
                                       env=env, timeout=4)

    outputs = json.loads(command("-t", "get_outputs"))
    first, second = [o["name"] for o in outputs]
    with tempfile.TemporaryFile(dir=root) as log:
        p = subprocess.Popen([root+"/multi"], env=env, stdout=log)
        try:
            def expect(needle):
                for _ in range(80):
                    if p.poll() is not None:
                        raise RuntimeError(f"multimonitor exited: {p.returncode}")
                    data = os.pread(log.fileno(), 8192, 0).decode()
                    if needle in data:
                        return
                    time.sleep(.05)
                raise RuntimeError(f"Expected {needle} in {data}")

            expect(f"{first}: 1.00x")
            expect(f"{second}: 1.00x")
            for scale in ("1.25", "1.50", "1.75", "2.00"):
                command("output", first, "scale", scale)
                expect(f"{first}: {scale}x")
            command("create_output")
            expect("Outputs: 3")
            third, = [o["name"] for o in json.loads(command("-t", "get_outputs"))
                      if o["name"] not in (first, second)]
            expect(f"{third}: 1.00x")
            command("output", third, "unplug")
            command("output", second, "unplug")
            expect("Outputs: 1")
            command("output", first, "scale", "1.25")
            subprocess.run([root+"/layer.test", "-test.v", "-test.timeout=20s",
                            "-test.run=^TestFractionalWindows$"],
                           env=dict(env, GOI_LAYER_FRACTIONAL="1"), cwd=root,
                           timeout=25, check=True)
            print(os.pread(log.fileno(), 8192, 0).decode())
        finally:
            p.terminate()
            p.wait(timeout=4)


def check(target):
    with tempfile.TemporaryDirectory() as root:
        env = dict(PATH=os.environ["PATH"], HOME=root, XDG_RUNTIME_DIR=root,
                   XDG_CONFIG_HOME=root, XDG_CACHE_HOME=root, XDG_DATA_HOME=root,
                   WLR_HEADLESS_OUTPUTS="2", WLR_RENDERER="pixman",
                   LIBGL_ALWAYS_SOFTWARE="1", GOI_LAYER_TEST="1", GOI_LAYER_POPUPS="1")
        if target == "kwin":
            cmd = ["kwin_wayland", "--virtual", "--output-count", "2",
                   "--socket", "wayland-0"]
        elif target == "sway":
            config = Path(root)/"sway.conf"
            config.write_text("xwayland disable\n")
            cmd = ["sway", "-c", str(config)]
            env.update(WLR_BACKENDS="headless")
            subprocess.run(["go", "build", "-o", root+"/multi", "./examples/layer-multimonitor"],
                           env=dict(os.environ, CGO_ENABLED="0"), check=True)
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
            if target == "sway":
                hotplug(env, root)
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
