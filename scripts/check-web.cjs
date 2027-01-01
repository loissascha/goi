// From the repo root with Playwright available: node scripts/check-web.cjs
const {chromium} = require("playwright");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const os = require("node:os");
const http = require("node:http");
const microphone = process.argv.includes("--microphone");
const webcam = process.argv.includes("--webcam");
const audioTracks = process.argv.includes("--audio-tracks");
const video = process.argv.includes("--video") || audioTracks;
const {execFileSync} = require("node:child_process");

async function check(dir, server) {
  const tool = path.join(dir, "goi-web");
  execFileSync("go", ["build", "-o", tool, "./cmd/goi-web"]);
  const browser = await chromium.launch({
    // Headless shell rejects getUserMedia even with a fake capture device.
    channel: (microphone || webcam) && !process.env.CHROMIUM ? "chromium" : undefined,
    executablePath: process.env.CHROMIUM || undefined,
    args: ["--enable-unsafe-swiftshader", "--use-angle=swiftshader", "--mute-audio",
      ...(process.argv.includes("--software-decode") ? ["--disable-accelerated-video-decode"] : []),
      ...(audioTracks ? ["--enable-blink-features=AudioVideoTracks"] : []),
      ...(microphone || webcam ? ["--use-fake-device-for-media-stream"] : [])],
  });
  try {
    const context = await browser.newContext({viewport: {width: 1280, height: 800},
      permissions: ["clipboard-read", "clipboard-write", "notifications"]});
    const page = await context.newPage();
    page.setDefaultTimeout(8000);
    const errors = [];
    page.on("pageerror", e => errors.push(e.message));
    page.on("console", m => {
      if (m.type() === "error" || /panic:|fatal error:|GL_INVALID|released function/.test(m.text())) errors.push(m.location().url + ": " + m.text());
    });
    const frames = () => page.evaluate(() => new Promise(resolve =>
      requestAnimationFrame(() => requestAnimationFrame(() => resolve()))));
    const ready = async () => {
      await page.waitForFunction(() => document.querySelector("#goi")?.width === innerWidth ||
        document.querySelector("#status")?.textContent.includes("exited"));
      assert.equal(await page.locator("#goi").evaluate(c => c.width === innerWidth), true,
        `${await page.locator("#status").textContent()} ${errors.join("\n")}`);
      await frames();
      assert.deepEqual(errors, []);
    };
    async function run(name, ...flags) {
      const key = name + (flags.includes("software") ? "-sw" : flags.includes("webgl2") ? "-gl" : "");
      console.log("Browser:", key);
      execFileSync(tool, ["-o", path.join(dir, key), ...flags, `./examples/${name}`]);
      await page.goto(`http://127.0.0.1:${server.address().port}/${key}/`);
      await ready();
    }
    const activate = async name => {
      await page.getByRole("button", {name, exact: true}).evaluate(el => el.click());
      await frames();
    };
    async function status(text) {
      try {
        await page.waitForFunction(s => document.querySelector("#goi-controls").textContent.includes(s), text);
      } catch (e) {
        console.error("Expected", text, "got", await page.locator("body").ariaSnapshot(), errors);
        throw e;
      }
    }
    if (video) {
      for (const renderer of ["webgl2", "software"]) {
        await run("video", "-renderer", renderer);
        assert.equal(await page.locator("#goi").getAttribute("data-active-renderer"), renderer);
        const media = page.locator("video");
        const loaded = () => page.waitForFunction(() => {
          const v = document.querySelector("video");
          return v?.readyState >= 2 && v.duration === 30 && v.videoWidth === 640;
        });
        await loaded();
        assert(await media.evaluate(v => v.paused && v.src.startsWith("blob:")));
        const dual = await media.evaluate(v => v.audioTracks?.length === 2);
        if (audioTracks) assert(dual, "Chromium did not expose both audio tracks");
        const switchAudio = async index => {
          await page.mouse.click(640, 666);
          await page.waitForFunction(i => {
            const tracks = document.querySelector("video").audioTracks;
            return tracks[i].enabled && !tracks[1 - i].enabled;
          }, index);
        };
        if (dual) {
          await switchAudio(1);
          assert(await media.evaluate(v => v.paused && v.currentTime === 0));
        }
        const captions = page.locator(".goi-subtitles");
        const cycle = () => page.mouse.click(1000, 666);
        const cue = text => page.waitForFunction(t => {
          const el = document.querySelector(".goi-subtitles");
          return t ? !el.hidden && el.textContent.includes(t) : el.hidden;
        }, text);
        await cue("");
        await cycle();
        await cue("One flash per second\nListen for the beep.");
        await cycle();
        await cue("Ein Blitz pro Sekunde");
        const play = () => page.mouse.click(180, 715);
        // Simulate one normal grant and one that arrives after pause.
        await page.evaluate(late => {
          window.locks = {requests: [], releases: 0};
          Object.defineProperty(navigator, "wakeLock", {value: {
            request(type) {
              locks.requests.push(type);
              if (!late && locks.requests.length === 2)
                return Promise.reject(new DOMException("Denied", "NotAllowedError"));
              const token = {release() { locks.releases++; return Promise.resolve(); }};
              if (late && locks.requests.length === 1)
                return new Promise(resolve => { locks.grant = () => resolve(token); });
              return Promise.resolve(token);
            }
          }});
        }, renderer === "software");
        await play();
        await page.waitForFunction(() => document.querySelector("video").currentTime > 0.3);
        assert.deepEqual(await page.evaluate(() => locks.requests), ["screen"]);
        if (dual) {
          await switchAudio(0);
          assert(await media.evaluate(v => !v.paused && v.currentTime >= 0.3));
        }
        await play();
        await page.waitForFunction(() => document.querySelector("video").paused);
        await frames();
        await page.evaluate(() => locks.grant?.());
        await page.waitForFunction(() => locks.releases === 1);
        const at = await media.evaluate(v => v.currentTime);
        await page.mouse.click(1020, 715);
        await page.waitForFunction(t => Math.abs(document.querySelector("video").currentTime - t) < 0.1, at + 5);
        await cue("Fünf Sekunden");
        await page.mouse.click(640, 760);
        await page.waitForFunction(() => document.querySelector("video").currentTime === 15);
        await cue("Grüße aus Österreich!");
        await cycle();
        await cue("");
        await page.setViewportSize({width: 840, height: 600});
        await page.waitForFunction(() => document.querySelector("video").clientWidth === 800);
        await page.setViewportSize({width: 1280, height: 800});
        await frames();
        await media.evaluate(v => { window.oldVideo = v; });
        await page.mouse.click(545, 92); // Expand
        await page.waitForFunction(() => oldVideo.getBoundingClientRect().top === 0);
        assert(await media.evaluate(v => v === oldVideo && v.currentTime === 15));
        // The middle reveals the native video; the panel above it is translucent.
        const alpha = y => page.evaluate(y => {
          const c = document.querySelector("#goi");
          const ctx = c.getContext("2d");
          if (ctx) return ctx.getImageData(640, y, 1, 1).data[3];
          const gl = c.getContext("webgl2"), pixel = new Uint8Array(4);
          gl.readPixels(640, c.height - y - 1, 1, 1, gl.RGBA, gl.UNSIGNED_BYTE, pixel);
          return pixel[3];
        }, y);
        assert.equal(await alpha(290), 0);
        const center = dual ? 431 : 409;
        assert.equal(await alpha(center), 255);
        await page.mouse.click(770, center); // +10 s
        await page.waitForFunction(() => oldVideo.currentTime === 25);
        await page.keyboard.press("j");
        await page.waitForFunction(() => oldVideo.currentTime === 15);
        await page.mouse.click(770, 25); // speed
        await frames();
        await page.mouse.click(770, 216);
        await page.waitForFunction(() => oldVideo.playbackRate === 1.5 && oldVideo.paused);
        await page.keyboard.press("m");
        await page.waitForFunction(() => oldVideo.volume === 0);
        await page.mouse.click(170, 25);
        await page.waitForFunction(() => oldVideo.volume === 1);
        await page.mouse.click(410, 25); // Volume opens with the slider focused.
        await frames();
        await page.keyboard.press("ArrowLeft");
        await page.waitForFunction(() => Math.abs(oldVideo.volume - 0.95) < 0.001);
        await page.keyboard.press("Escape");
        await frames();
        await page.keyboard.press("ArrowRight");
        await frames();
        assert(await media.evaluate(v => Math.abs(v.volume - 0.95) < 0.001));
        await page.mouse.click(980, 25);
        await frames();
        await page.mouse.click(980, 106);
        await cue("Hello, world!");
        await page.mouse.click(640, center);
        await page.waitForFunction(() => !oldVideo.paused);
        await page.waitForFunction(() => oldVideo.currentTime > 20);
        assert.equal(await alpha(center), 0);
        await page.mouse.move(440, 350);
        await frames();
        assert.equal(await alpha(center), 255);
        await page.keyboard.press("k");
        await page.waitForFunction(() => oldVideo.paused);
        await page.mouse.click(640, 780);
        await page.waitForFunction(() => oldVideo.currentTime === 15);
        await page.mouse.click(65, 27); // Restore
        await frames();
        await page.waitForFunction(() => oldVideo.getBoundingClientRect().top === 66);
        assert(await media.evaluate(v => v === oldVideo && v.currentTime === 15));
        await page.mouse.click(100, 40);
        await page.keyboard.insertText(`http://127.0.0.1:${server.address().port}/clip.mp4?id=7&token=sample%2Btoken`);
        await frames();
        await page.mouse.click(550, 40);
        await page.waitForFunction(() => !oldVideo.isConnected && !oldVideo.hasAttribute("src"));
        await loaded();
        assert(await media.evaluate(v => v.src.startsWith("http:")));
        await page.mouse.click(100, 40);
        await page.keyboard.insertText(`http://127.0.0.1:${server.address().port}/sample.vtt`);
        await frames();
        await page.mouse.click(740, 40);
        await cue("Remote <b> & café");
        assert.equal(await captions.locator("b").count(), 0);
        await play();
        await page.waitForFunction(() => !document.querySelector("video").paused);
        await cue("Second cue");
        await page.mouse.click(1040, 40);
        await page.waitForFunction(() => document.querySelector("video")?.src.startsWith("blob:"));
        await loaded();
        assert.equal(await media.count(), 1);
        const denied = renderer === "webgl2" ? 1 : 0;
        await page.waitForFunction(n => locks.requests.length > 1 &&
          locks.requests.length === locks.releases + n, denied);
        await play();
        await page.waitForFunction(n => locks.requests.length === locks.releases + n + 1, denied);
        await page.evaluate(() => {
          Object.defineProperty(document, "hidden", {configurable: true, value: true});
          document.dispatchEvent(new Event("visibilitychange"));
          delete document.hidden;
        });
        await page.waitForFunction(n => locks.requests.length === locks.releases + n, denied);
        assert.deepEqual(errors, []);
      }
      return;
    }
    if (webcam) {
      await context.grantPermissions(["camera"]);
      await run("webcam");
      await page.evaluate(() => {
        const get = navigator.mediaDevices.getUserMedia.bind(navigator.mediaDevices);
        navigator.mediaDevices.getUserMedia = async options => {
          if (options.audio !== false) throw new Error("Unexpected audio request");
          const stream = await get(options);
          window.cameraTrack = stream.getVideoTracks()[0];
          return stream;
        };
      });
      for (let i = 0; i < 2; i++) {
        await activate("Start preview");
        await status("frames displayed");
        await page.waitForFunction(() => /[1-9]\d+ frames displayed/.test(document.querySelector("#goi-controls").textContent));
        // Exclude the frame counter: verify that the preview pixels change.
        const preview = () => page.screenshot({clip: {x: 400, y: 200, width: 480, height: 420}});
        const before = await preview();
        await page.waitForFunction(() => /[3-9]\d+ frames displayed/.test(document.querySelector("#goi-controls").textContent));
        assert(!before.equals(await preview()));
        await activate("Stop preview");
        await page.waitForFunction(() => cameraTrack.readyState === "ended");
      }
      await page.evaluate(() => {
        const get = navigator.mediaDevices.getUserMedia;
        navigator.mediaDevices.getUserMedia = options => new Promise(resolve => {
          window.grant = () => resolve(get(options));
        });
      });
      await activate("Start preview");
      await status("Opening camera");
      await activate("Stop preview");
      await page.evaluate(() => { window.cameraTrack = null; window.grant(); });
      await page.waitForFunction(() => window.cameraTrack?.readyState === "ended");
      await page.evaluate(() => {
        navigator.mediaDevices.getUserMedia = () => Promise.reject(new DOMException("Test denial", "NotAllowedError"));
      });
      await activate("Start preview");
      await status("NotAllowedError");
      assert.deepEqual(errors, []);
      if (!microphone) return;
    }
    if (microphone) {
      await context.grantPermissions(["microphone"]);
      await run("microphone");
      await page.evaluate(() => {
        const get = navigator.mediaDevices.getUserMedia.bind(navigator.mediaDevices);
        navigator.mediaDevices.getUserMedia = async options => {
          const stream = await get(options);
          window.micTrack = stream.getAudioTracks()[0];
          return stream;
        };
      });
      for (let i = 0; i < 2; i++) {
        await page.mouse.click(100, 175);
        await status("Listening:");
        await page.waitForFunction(() => /[1-9]\d+ frames captured/.test(document.querySelector("#goi-controls").textContent));
        await activate("Stop listening");
        await page.waitForFunction(() => micTrack.readyState === "ended");
      }
      await page.evaluate(() => {
        const get = navigator.mediaDevices.getUserMedia;
        navigator.mediaDevices.getUserMedia = options => new Promise(resolve => {
          window.grant = () => resolve(get(options));
        });
      });
      await activate("Start listening");
      await status("Opening:");
      await activate("Stop listening");
      await page.evaluate(() => { window.micTrack = null; window.grant(); });
      await page.waitForFunction(() => window.micTrack?.readyState === "ended");
      await page.evaluate(() => {
        navigator.mediaDevices.getUserMedia = () => Promise.reject(new DOMException("Test denial", "NotAllowedError"));
      });
      await activate("Start listening");
      await status("NotAllowedError");
      assert.deepEqual(errors, []);
      return;
    }
    await run("showcase", "-pwa", "-name", "Goi test");
    assert.match(await page.locator('link[rel="icon"]').getAttribute("href"), /^data:image\/png;base64,/);
    await page.waitForFunction(() => navigator.serviceWorker.controller);
    await page.context().setOffline(true);
    await page.reload();
    await ready();
    await page.context().setOffline(false);
    await page.mouse.click(912, 38);
    await status("Native pickers");
    const single = page.waitForEvent("filechooser");
    await page.mouse.click(120, 230);
    assert.equal((await single).isMultiple(), false);
    await page.locator('input[type="file"]').dispatchEvent("cancel");
    await status("Canceled");
    const file = {name: "hello.txt", mimeType: "text/plain", buffer: Buffer.from("hello")};
    const chooser = page.waitForEvent("filechooser");
    await page.mouse.click(120, 262);
    await (await chooser).setFiles([file, {...file, name: "two.txt"}]);
    await status("Selected 2 file(s)");
    await activate("Read first file (up to 8 MiB)");
    await status("Read 5 bytes from hello.txt");
    const download = page.waitForEvent("download");
    await activate("Download example.txt");
    assert.equal(fs.readFileSync(await (await download).path(), "utf8"), "Hello from Goi!\n");
    await page.evaluate(() => {
      const dt = new DataTransfer();
      dt.items.add(new File(["abc"], "drop.txt"));
      document.querySelector("#goi").dispatchEvent(new DragEvent("drop", {dataTransfer: dt}));
    });
    await status("Dropped 1 item(s)");
    await activate("Read first file (up to 8 MiB)");
    await status("Read 3 bytes from drop.txt");
    const folder = path.join(dir, "folder");
    fs.mkdirSync(folder);
    fs.writeFileSync(path.join(folder, "sample.txt"), "test");
    const selection = page.waitForEvent("filechooser");
    await page.mouse.click(100, 325);
    await (await selection).setFiles(folder);
    await status("folder/sample.txt");
    await page.mouse.click(100, 413);
    await page.waitForFunction(() => !!document.fullscreenElement);
    await page.mouse.click(100, 413);
    await page.waitForFunction(() => !document.fullscreenElement);
    await frames();
    await page.mouse.click(510, 325);
    if (await page.evaluate(() => Notification.permission === "denied")) {
      await status("notification permission denied");
      console.log("Notifications denied by headless browser; checking delivery with a stub");
      await page.evaluate(() => {
        Object.defineProperty(window.Notification, "permission", {value:"granted"});
        ServiceWorkerRegistration.prototype.showNotification = async (title, options) => {
          window.sent = [title, options.body];
        };
      });
      await page.mouse.click(510, 325);
      await status("Notification sent");
      assert.deepEqual(await page.evaluate(() => window.sent), ["Widget gallery", "Hello from Goi!"]);
    } else {
      await status("Notification sent");
      await page.evaluate(async () => {
        const registration = await navigator.serviceWorker.ready;
        const notifications = await registration.getNotifications();
        if (!notifications.some(n => n.body === "Hello from Goi!")) throw Error("Notification missing");
        notifications.forEach(n => n.close());
      });
    }
    await page.context().route("https://go.dev/**", route => route.fulfill({body: "Test link"}));
    const popup = page.waitForEvent("popup");
    await page.mouse.click(500, 233);
    const tab = await popup;
    await tab.waitForURL("https://go.dev/");
    await tab.close();
    const mobile = await browser.newPage({viewport: {width: 390, height: 640}, isMobile: true,
      hasTouch: true, deviceScaleFactor: 2});
    mobile.on("pageerror", e => errors.push(e.message));
    await mobile.goto(page.url() + "?goi-renderer=software");
    await mobile.waitForFunction(() => document.querySelector("#goi").width === 780);
    assert.equal(await mobile.locator("#goi").getAttribute("data-active-renderer"), "software");
    await mobile.touchscreen.tap(90, 345);
    await mobile.waitForFunction(() => document.activeElement.id === "goi-input");
    await mobile.keyboard.type("Hello");
    await mobile.waitForFunction(() => document.querySelector("#goi-controls").textContent.includes("Hello"));
    const session = await mobile.context().newCDPSession(mobile);
    const touch = (type, points) => session.send("Input.dispatchTouchEvent", {type, touchPoints: points.map(([x, y], id) => ({x, y, id}))});
    await touch("touchStart", [[140, 540]]);
    await touch("touchMove", [[140, 410]]);
    await touch("touchMove", [[140, 270]]);
    await touch("touchEnd", []);
    await mobile.waitForFunction(() => document.querySelector('[aria-label="Name your signal..."]')?.hidden);
    const header = await mobile.evaluate(() => [...document.querySelector("#goi").getContext("2d").getImageData(55, 55, 1, 1).data]);
    await touch("touchStart", [[100, 120], [200, 120]]);
    await touch("touchMove", [[50, 120], [250, 120]]);
    await touch("touchEnd", []);
    await mobile.waitForFunction(previous => document.querySelector("#goi").getContext("2d").getImageData(55, 55, 1, 1).data.some((v,i) => v !== previous[i]), header);
    await mobile.close();
    await run("todo", "-pwa");
    await page.waitForFunction(() => navigator.serviceWorker.controller);
    await page.mouse.click(125, 85);
    await page.keyboard.type("Test this");
    await page.keyboard.insertText(" café");
    await page.keyboard.press("Control+a");
    await page.keyboard.press("Control+x");
    await frames();
    assert.equal(await page.evaluate(() => navigator.clipboard.readText()), "Test this café");
    await page.keyboard.press("Control+v");
    await page.keyboard.type("!");
    await page.keyboard.press("Control+a");
    await page.keyboard.press("Control+c");
    await frames();
    assert.equal(await page.evaluate(() => navigator.clipboard.readText()), "Test this café!");
    await page.keyboard.press("Enter");
    await status("Tasks saved");
    assert.equal(await page.evaluate(() => sessionStorage.length), 0);
    await page.mouse.click(125, 85);
    await page.keyboard.type("Draft");
    await status("Draft");
    await page.context().setOffline(true);
    await page.reload();
    await ready();
    await page.context().setOffline(false);
    assert.equal(await page.getByRole("checkbox", {name: "Test this café!"}).count(), 1);
    await status("Draft");
    await page.setViewportSize({width: 365, height: 500});
    await ready();
    await page.setViewportSize({width: 1280, height: 800});
    const another = await page.context().newPage();
    await another.goto(page.url());
    await another.getByRole("checkbox", {name: "Test this café!"}).waitFor({state:"attached"});
    assert.ok(!(await another.locator("#goi-controls").textContent()).includes("Draft"));
    await another.close();
    await page.addInitScript(() => {
      if (location.search === "?blocked") {
        for (const name of ["indexedDB", "sessionStorage"]) {
          Object.defineProperty(window, name, {get() { throw new DOMException("Blocked", "SecurityError"); }});
        }
      }
    });
    await page.goto(page.url()+"?blocked");
    await ready();
    await status("Changes will stay in memory");
    await run("files");
    const chooseFolder = page.waitForEvent("filechooser");
    await page.mouse.click(220,40);
    await (await chooseFolder).setFiles(folder);
    await status("Selected 1 file(s)");
    await status("/folder");
    await page.mouse.click(1210,85);
    await frames();
    await page.mouse.dblclick(320,218);
    await status("sample.txt   /   4 bytes");
    await page.addInitScript(() => {
      if (!/^\/(sound|stream)\/$/.test(location.pathname)) return;
      const start = AudioBufferSourceNode.prototype.start;
      window.audio = {samples: 0, nonzero: false};
      AudioBufferSourceNode.prototype.start = function(...args) {
        const buf = this.buffer;
        audio.samples += buf.length;
        audio.channels = buf.numberOfChannels;
        audio.nonzero ||= buf.getChannelData(0).some(v => v !== 0);
        audio.context = this.context;
        return start.apply(this, args);
      };
    });
    await run("sound");
    await page.mouse.click(100, 175);
    await status("Submitted");
    await status("Ready");
    await page.waitForFunction(() => audio.context?.state === "closed");
    assert.deepEqual(await page.evaluate(() => [audio.samples, audio.channels, audio.nonzero]), [22050, 1, true]);
    await page.mouse.click(100, 130);
    await page.mouse.click(100, 175);
    await page.waitForFunction(() => audio.samples > 44100);
    await page.mouse.click(100, 222);
    await page.waitForFunction(() => audio.context.state === "closed");
    await run("stream");
    await page.mouse.click(100, 85);
    await status("frames submitted");
    await page.waitForFunction(() => /[1-9]\d+ frames submitted/.test(document.querySelector("#goi-controls").textContent));
    await page.waitForFunction(() => audio.channels === 2 && audio.nonzero);
    await page.keyboard.press("Escape");
    await page.waitForFunction(() => !!document.querySelector('[aria-label="Play"]'));
    await run("inspector");
    await page.mouse.move(822, 300);
    await page.mouse.down();
    await page.mouse.move(635, 300);
    await page.mouse.up();
    await frames();
    await page.mouse.click(1190, 40);
    await page.waitForFunction(async () => {
      const db = await new Promise((resolve, reject) => {
        const req = indexedDB.open("goi.storage.v1");
        req.onsuccess = () => resolve(req.result);
        req.onerror = () => reject(req.error);
      });
      try {
        return await new Promise((resolve, reject) => {
          const req = db.transaction("entries").objectStore("entries").get(["io.github.loissascha.goi.inspector", "layout"]);
          req.onsuccess = () => resolve(req.result && JSON.parse(new TextDecoder().decode(req.result)).Left < 0.55);
          req.onerror = () => reject(req.error);
        });
      } finally { db.close(); }
    });
    await page.reload();
    await ready();
    await page.mouse.move(635,300);
    await frames();
    assert.equal(await page.locator("#goi").evaluate(c => getComputedStyle(c).cursor), "ew-resize");
    await run("exchange");
    await page.mouse.click(800, 304);
    await status("Copied");
    await page.mouse.click(1100, 304);
    await status("Pasted PNG");
    await run("accessibility");
    const checkbox = page.getByRole("checkbox", {name: "High contrast"});
    await checkbox.evaluate(el => el.click());
    await frames();
    assert.equal(await checkbox.getAttribute("aria-checked"), "true");
    await run("canvas", "-renderer", "software");
    const activeRenderer = () => page.locator("#goi").getAttribute("data-active-renderer");
    assert.equal(await activeRenderer(), "software");
    const sample = () => page.evaluate(() => {
      const src = document.querySelector("#goi"), copy = document.createElement("canvas");
      copy.width = src.width;
      copy.height = src.height;
      const ctx = copy.getContext("2d");
      ctx.drawImage(src, 0, 0);
      return [...ctx.getImageData(640, 165, 1, 1).data];
    });
    const software = await sample();
    await run("canvas");
    assert.equal(await activeRenderer(), "webgl2");
    const calls = await page.evaluate(() => {
      const log = [];
      const gl = {TRIANGLES: 4, COLOR_BUFFER_BIT: 16384};
      for (const name of ["scissor", "uniform4i", "drawArrays", "clearColor", "clear"]) {
        gl[name] = (...args) => log.push([name, ...args]);
      }
      const commands = new Int32Array([15, 30, 45, 50, 1, 2, 3, 4, 6, 12,
        30, 60, 10, 10, 0, 0, 0, 0, 18, -1]);
      document.querySelector("#goi").goiDrawBatches(gl, "bounds", new Uint8Array(commands.buffer));
      return log;
    });
    assert.deepEqual(calls, [
      ["scissor", 15, 30, 45, 50], ["uniform4i", "bounds", 1, 2, 3, 4], ["drawArrays", 4, 6, 12],
      ["scissor", 30, 60, 10, 10], ["clearColor", 0, 0, 0, 0], ["clear", 16384],
      ["uniform4i", "bounds", 0, 0, 0, 0],
    ]);
    assert.equal(await page.evaluate(() => document.querySelector("#goi").getContext("webgl2")?.getError()), 0);
    const gpu = await sample();
    assert.ok(gpu.every((v, i) => Math.abs(v - software[i]) <= 2), `${gpu} vs ${software}`);
    await page.mouse.move(640, 165);
    await page.mouse.down();
    await page.mouse.move(120, 210);
    await frames();
    assert.notDeepEqual(await sample(), gpu);
    await page.mouse.up();
    await frames();
    await page.evaluate(() => {
      const canvas = document.querySelector("#goi");
      const ext = canvas.getContext("webgl2").getExtension("WEBGL_lose_context");
      canvas.addEventListener("webglcontextlost", () => setTimeout(() => ext.restoreContext(), 100), {once:true});
      canvas.addEventListener("webglcontextrestored", () => { window.restored = true; }, {once:true});
      ext.loseContext();
    });
    await page.waitForFunction(() => window.restored);
    await frames();
    assert.deepEqual(await sample(), gpu);
    await page.addInitScript(() => {
      if (location.pathname.endsWith("/canvas/")) {
        const get = HTMLCanvasElement.prototype.getContext;
        HTMLCanvasElement.prototype.getContext = function(kind, ...args) {
          return kind === "webgl2" ? null : get.call(this, kind, ...args);
        };
      }
    });
    await page.reload();
    await ready();
    assert.equal(await activeRenderer(), "software");
    assert.ok(await page.evaluate(() => !!document.querySelector("#goi").getContext("2d")));
    assert.deepEqual(await sample(), software);
    for (const renderer of ["software", "webgl2"]) {
      await run("studio", "-renderer", renderer);
      const cursor = () => page.locator("#goi").evaluate(c => getComputedStyle(c).cursor);
      for (const x of [788, 798, 808]) {
        await page.mouse.move(x, 300);
        await frames();
        assert.equal(await cursor(), "ew-resize");
      }
      await page.mouse.down();
      await page.mouse.move(640, 300);
      await frames();
      assert.equal(await cursor(), "ew-resize");
      await page.mouse.up();
      await frames();
      assert.equal(await cursor(), "ew-resize");
      await page.mouse.move(500, 300);
      await frames();
      assert.equal(await cursor(), "grab");
    }
    assert.equal(await page.evaluate(() => document.querySelector("#goi").getContext("webgl2")?.getError()), 0);
    if (process.argv.includes("--extended")) {
      const report = [];
      page.on("console", m => report.push(m.text()));
      await run("performance");
      await page.waitForFunction(() => document.getElementById("status").textContent === "Application closed.", null, {timeout: 20000});
      assert.ok(report.some(s => s.includes("backend=goiweb")));
      console.log(report.filter(s => /idle:|worker wake:|animation period=/.test(s)).join("\n"));
      for (const name of ["colors", "docking", "editor", "envelope", "fonts", "forms", "images",
        "largeedit", "layers", "linked", "preferences", "starterchecklist", "startertext", "vector", "window", "windows", "workspace"]) {
        await run(name);
        await page.keyboard.press("Tab");
        await page.mouse.move(380, 240);
        await page.mouse.wheel(0, 120);
        await frames();
      }
    }
    assert.deepEqual(errors, []);
  } finally {
    await browser.close();
  }
}

const dir = fs.mkdtempSync(path.join(os.tmpdir(), "goi-web-"));
const server = http.createServer((req, res) => {
  if (req.url === "/favicon.ico") return res.writeHead(204).end();
  if (video && req.url === "/sample.vtt") {
    res.setHeader("Content-Type", "text/vtt");
    return res.end("WEBVTT\n\n00:00.000 --> 00:01.000\nRemote &lt;b&gt; &amp; café\n\n00:01.000 --> 00:04.000\nSecond cue\n");
  }
  if (video && req.url === "/clip.mp4?id=7&token=sample%2Btoken") {
    res.setHeader("Content-Type", "video/mp4");
    return res.end(fs.readFileSync("examples/video/check.mp4"));
  }
  const [, app, asset] = /^\/([a-z-]+)\/([\w.-]*)$/.exec(req.url.split("?")[0]) || [];
  const file = asset || "index.html";
  if (!app || !/^[\w-]+\.(html|js|wasm|webmanifest|png)$/.test(file) || !fs.existsSync(path.join(dir, app, file))) {
    res.writeHead(404).end();
    return;
  }
  res.setHeader("Content-Type", {html: "text/html", js: "text/javascript", wasm: "application/wasm",
    webmanifest: "application/manifest+json", png: "image/png"}[file.split(".").pop()]);
  fs.createReadStream(path.join(dir, app, file)).pipe(res);
});
server.listen(0, "127.0.0.1", async () => {
  try { await check(dir, server); }
  finally {
    server.close();
    fs.rmSync(dir, {recursive: true, force: true});
  }
});
