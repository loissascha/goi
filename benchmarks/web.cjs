// Run from the repository root with Playwright available to Node.
const {chromium} = require("playwright");
const {execFileSync} = require("node:child_process");
const fs = require("node:fs");
const http = require("node:http");
const os = require("node:os");
const path = require("node:path");

const renderer = process.env.RENDERER || "webgl2";
const samples = Number(process.env.FRAMES || 120);
const scenarios = ["idle", "text", "tiles", "posters", "wheel", "reverse"];
const decoders = ["decode-go", "decode-fallback", "decode-worker"];

function instrument({scenario, samples}) {
  const raf = window.requestAnimationFrame.bind(window);
  const frames = [];
  let replies = 0;
  if (scenario === "decode-fallback") window.Worker = undefined;
  if (scenario === "decode-worker") {
    window.Worker = class extends Worker {
      constructor(...args) {
        super(...args);
        this.addEventListener("message", e => {
          if (e.data instanceof Uint8ClampedArray) replies++;
        });
      }
    };
  }
  let bytes = 0, draws = 0, paints = 0, n = -12;
  for (const [proto, names] of [
    [window.WebGL2RenderingContext?.prototype, ["texImage2D", "texSubImage2D", "drawArrays"]],
    [CanvasRenderingContext2D.prototype, ["putImageData"]],
  ]) {
    if (!proto) continue;
    for (const name of names) {
      const original = proto[name];
      proto[name] = function(...args) {
        if (name === "drawArrays") draws++;
        else if (name === "putImageData") paints++;
        else bytes += args.at(-1)?.byteLength || 0;
        return original.apply(this, args);
      };
    }
  }
  window.requestAnimationFrame = callback => raf(t => {
    if (window.report) return callback(t);
    const canvas = document.querySelector("#goi");
    if (n === 0) window.measuring = true;
    const start = performance.now();
    bytes = draws = paints = 0;
    if (n >= 0 && scenario !== "idle") {
      let deltaY = scenario === "wheel" ? 100 : 10;
      if (scenario === "reverse") deltaY = n % 32 < 16 ? 47 : -47;
      canvas.dispatchEvent(new WheelEvent("wheel", {clientX: 400, clientY: 400, deltaY, cancelable: true}));
    }
    callback(t);
    const end = performance.now();
    const work = end - start;
    if (n++ < 0) return;
    frames.push({t, start, end, work, bytes, draws, paints, cell: window.topCell, loaded: window.loaded});
    if (frames.length !== samples) return;
    const gl = canvas.dataset.activeRenderer === "webgl2" && canvas.getContext("webgl2");
    const ext = gl && gl.getExtension("WEBGL_debug_renderer_info");
    window.report = {frames, renderer: canvas.dataset.activeRenderer, loaded: window.loaded, replies,
      gpu: ext ? gl.getParameter(ext.UNMASKED_RENDERER_WEBGL) : null,
      error: gl ? gl.getError() : 0};
  });
}

function summary(scenario, {frames, renderer: active, gpu, error, loaded, replies}) {
  if (scenario.startsWith("decode-") && (loaded !== 36 || (scenario === "decode-worker" && replies !== 36))) {
    throw Error(`${scenario}: ${loaded || 0}/36 decoded, ${replies} worker replies. Increase FRAMES or check worker support.`);
  }
  const positions = new Set(frames.map(f => f.cell)).size;
  const sum = key => frames.reduce((s, f) => s + f[key], 0);
  const painted = sum("draws") + sum("paints");
  if (active !== renderer || error || !frames[0].cell ||
      (scenario === "idle" ? positions !== 1 : positions < 2 || !painted)) {
    throw Error(`${scenario}: renderer=${active}, GL error=${error}, positions=${positions}`);
  }
  const work = frames.map(f => f.work).sort((a,b) => a-b);
  const gaps = frames.slice(1).map((f,i) => f.t - frames[i].t).sort((a,b) => a-b);
  const percentile = (a,p) => +a[Math.ceil(a.length*p)-1].toFixed(3);
  const bursts = loaded && Array.from({length: 6}, (_, i) =>
    frames.find(f => f.loaded >= (i+1)*6).end - frames[i*10].start);
  return {scenario, renderer, gpu, samples, positions, loaded, workerReplies: replies,
    burstMaxMs: bursts && +Math.max(...bursts).toFixed(3),
    workMedianMs: percentile(work,.5), workP95Ms: percentile(work,.95), workMaxMs: percentile(work,1),
    intervalMedianMs: percentile(gaps,.5), intervalP95Ms: percentile(gaps,.95),
    intervalMaxMs: percentile(gaps,1), gapsOver25ms: gaps.filter(ms => ms > 25).length,
    over16ms: work.filter(ms => ms > 1000/60).length,
    textureBytes: sum("bytes"), draws: sum("draws"), canvasPaints: sum("paints")};
}

async function main() {
  const selected = process.argv.length > 2 ? process.argv.slice(2) : scenarios;
  if (samples < 70 && selected.some(s => s.startsWith("decode-"))) throw Error("Decode scenarios need FRAMES >= 70");
  if (!Number.isInteger(samples) || samples < 10 || !["software", "webgl2"].includes(renderer)
      || selected.some(s => !scenarios.includes(s) && !decoders.includes(s))) throw Error("Invalid benchmark options");
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "goi-bench-"));
  const types = {"/": "text/html", "/app.wasm": "application/wasm", "/wasm_exec.js": "text/javascript"};
  const server = http.createServer((req,res) => {
    if (!Object.hasOwn(types,req.url)) return res.writeHead(404).end();
    res.setHeader("Content-Type", types[req.url]);
    fs.createReadStream(path.join(dir, req.url === "/" ? "index.html" : req.url)).pipe(res);
  });
  let browser;
  try {
    execFileSync("go", ["run", "./cmd/goi-web", "-renderer", renderer, "-o", dir, "./benchmarks/web"],
      {stdio: ["ignore", 2, 2]});
    await new Promise(resolve => server.listen(0, "127.0.0.1", resolve));
    browser = await chromium.launch({executablePath: process.env.CHROMIUM || undefined,
      args: process.env.GPU === "1" ? ["--enable-gpu", "--use-angle=gl"] :
        ["--enable-unsafe-swiftshader", "--use-angle=swiftshader"]});
    for (const scenario of selected) {
      const page = await browser.newPage({viewport: {width: 1800, height: 1200}, deviceScaleFactor: 1});
      page.on("pageerror", e => console.error(e));
      await page.addInitScript(instrument, {scenario, samples});
      await page.goto(`http://127.0.0.1:${server.address().port}/#${scenario}`);
      await page.waitForFunction(() => !!window.report, null, {polling: 50, timeout: 60000 + samples * 100});
      const result = summary(scenario, await page.evaluate(() => window.report));
      console.log(JSON.stringify({chromium: browser.version(), ...result}));
      await page.close();
    }
  } finally {
    await browser?.close();
    server.close();
    fs.rmSync(dir, {recursive: true, force: true});
  }
}
main().catch(e => { console.error(e); process.exitCode = 1; });
