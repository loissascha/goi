// Run from the repository root with Playwright available.
const {chromium} = require("playwright");
const {execFileSync} = require("node:child_process");
const fs = require("node:fs");
const http = require("node:http");
const os = require("node:os");
const path = require("node:path");
const assert = require("node:assert/strict");

function build(dir) {
  const flags = process.argv.includes("--check") ? ["-pwa"] : [];
  execFileSync("go", ["run", "./cmd/goi-web", ...flags, "-o", dir, "./benchmarks/worker"], {stdio:"inherit"});
  if (process.argv.includes("--check")) return;
  // Observe linear memory in the benchmark only; leave the application,
  // worker startup, message protocol and task scheduling intact.
  fs.appendFileSync(path.join(dir, "wasm_exec.js"), `
    const runGo = Go.prototype.run;
    Go.prototype.run = function(app) {
      self.linearBytes = () => app.exports.mem.buffer.byteLength;
      if (!self.document) {
        const send = self.postMessage.bind(self);
        self.postMessage = (data, ...rest) => {
          data.linearBytes = linearBytes();
          send(data, ...rest);
        };
      }
      return runGo.call(this, app);
    };`);
}

async function check(page) {
  const submit = (action, timeout = 3000) => page.evaluate(([action, timeout]) =>
    new Promise(resolve => probe(action, timeout, resolve)), [action,timeout]);
  const set = async (n, mode, idle = 0) => {
    await page.waitForFunction(() => counts()[0] === 0);
    assert.equal(await page.evaluate(args => configure(...args), [n,mode,idle]), "");
  };
  assert.deepEqual(await page.evaluate(() => counts()), [0,0,0,2]);
  assert.equal(await submit("default"), "remote");
  assert.equal(await submit("error"), "test error");
  assert.match(await submit("panic"), /task panicked/);
  assert.equal(await submit("again"), "remote");
  assert.match(await submit("wait", 40), /deadline exceeded/);
  assert.equal(await submit("restart"), "remote");
  assert.match(await submit("crash"), /worker failed/);
  assert.equal(await submit("recovered"), "remote");
  await set(2,"worker",100);
  assert.deepEqual(await page.evaluate(() =>
    Promise.all(Array.from({length:6}, () => new Promise(resolve => probe("multi",3000,resolve))))),
    Array(6).fill("remote"));
  await page.waitForFunction(() => counts()[2] === 0);
  assert.equal(await page.evaluate(() => __goiWorker.active.size), 0);
  assert.equal(await submit("after idle"), "remote");
  await set(1,"auto");
  await page.evaluate(() => {window.Worker = class {constructor() {throw new DOMException("blocked","SecurityError")}}});
  assert.equal(await submit("fallback"), "local");
  await set(1,"worker");
  assert.match(await submit("required"), /unavailable/);
  await set(1,"local");
  assert.equal(await submit("local"), "local");
  await page.waitForFunction(() => navigator.serviceWorker.controller);
  await page.context().setOffline(true);
  await page.reload();
  await page.waitForFunction(() => window.probe);
  await set(1,"worker");
  assert.equal(await submit("offline"), "remote");
  assert.equal(await page.evaluate(() => __goiWorker.active.size), 1);
  await page.evaluate(() => {window.closeBenchmark = true;});
  await page.waitForFunction(() => !window.__goiWorker);
  assert.equal(await page.evaluate(() => liveWorkers()), 0);
  console.log("Browser worker checks passed");
}

async function measure() {
  const now = () => performance.now();
  const raf = () => new Promise(requestAnimationFrame);
  const round = x => +x.toFixed(4);
  const stats = a => {
    a.sort((x,y) => x-y);
    return [a[Math.floor(a.length/2)], a[Math.ceil(a.length*.95)-1], a.at(-1)].map(round);
  };
  const expected = [124,65659,1048699,65536,10240,163840,1230000,535009131,537663565,65536,491520];
  const run = i => new Promise((resolve,reject) => launch(i, value => {
    if (value !== expected[i]) reject(Error(cases[i]+": "+value));
    else resolve();
  }));
  const output = {memoryBefore:memory(), startup:[], cases:{}, frames:{}, throughput:{}};
  const set = (mode,n=1) => {
    const error = configure(n,mode,0);
    if (error) throw Error(error);
  };
  for (let i=0; i<7; i++) {
    set("worker");
    const start = now();
    await run(0);
    output.startup.push(round(now()-start));
  }
  output.memoryCold = memory();
  for (const mode of ["local","worker"]) {
    set(mode);
    for (let i=0; i<cases.length; i++) {
      const result = output.cases[cases[i]] ??= {};
      const repeats = i < 3 ? 20 : 1;
      const times = [];
      for (let j=-3; j<21; j++) {
        await raf();
        const start = now();
        for (let k=0; k<repeats; k++) await run(i);
        if (j>=0) times.push((now()-start)/repeats);
      }
      result[mode] = stats(times);
    }
  }
  output.memoryWarm = memory();
  for (const [mode, index] of [["idle",-1],["sortLocal",8],["sortWorker",8],["scanLocal",10],["scanWorker",10]]) {
    set(mode.endsWith("Worker") ? "worker" : "local");
    if (index >= 0) await run(index);
    await raf();
    const frames = [];
    window.recordFrame = () => frames.push(now());
    for (let j=0; j<24; j++) {
      await raf();
      await raf();
      if (index >= 0) await run(index);
    }
    await raf();
    await raf();
    window.recordFrame = () => {};
    const gaps = frames.slice(1).map((t,i) => t-frames[i]);
    output.frames[mode] = {intervals:gaps.length, over25:gaps.filter(t=>t>25).length, ms:stats(gaps)};
  }
  for (const mode of ["local","one","two"]) {
    set(mode === "local" ? "local" : "worker", mode === "two" ? 2 : 1);
    const batch = () => Promise.all(Array.from({length:8}, () => run(8)));
    await batch();
    const times = [];
    for (let n=0; n<5; n++) {
      await raf();
      const t = now();
      await batch();
      times.push(round(now()-t));
    }
    output.throughput[mode] = times;
  }
  output.memoryTwo = memory();
  set("auto");
  return output;
}

async function main() {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(),"goi-worker-"));
  const files = {"/":"index.html","/app.wasm":"app.wasm","/wasm_exec.js":"wasm_exec.js"};
  for (const name of ["sw.js","app.webmanifest","icon-192.png","icon-512.png"]) files["/"+name] = name;
  const requests = {};
  const server = http.createServer((req,res) => {
    if (!Object.hasOwn(files,req.url)) return res.writeHead(404).end();
    requests[req.url] = (requests[req.url] || 0)+1;
    res.setHeader("Content-Type",req.url.endsWith(".wasm") ? "application/wasm" :
      req.url.endsWith(".js") ? "text/javascript" : req.url.endsWith(".png") ? "image/png" :
      req.url.endsWith(".webmanifest") ? "application/manifest+json" : "text/html");
    fs.createReadStream(path.join(dir,files[req.url])).pipe(res);
  });
  let browser;
  try {
    build(dir);
    await new Promise(resolve => server.listen(0,"127.0.0.1",resolve));
    browser = await chromium.launch({executablePath:process.env.CHROMIUM || undefined,
      args:["--enable-gpu","--use-angle=gl"]});
    const page = await browser.newPage({viewport:{width:900,height:700}});
    page.on("pageerror", e => console.error(e));
    page.on("console", m => console.error(m.text()));
    await page.addInitScript(() => {
      const pool = new Map();
      window.liveWorkers = () => pool.size;
      window.memory = () => [linearBytes(), ...pool.values()];
      window.Worker = class extends Worker {
        constructor(...args) {
          super(...args);
          this.addEventListener("message", e => pool.set(this,e.data.linearBytes));
        }
        terminate() {
          pool.delete(this);
          super.terminate();
        }
      };
    });
    await page.goto(`http://127.0.0.1:${server.address().port}/`);
    await page.waitForFunction(() => window.launch && document.querySelector("#goi").dataset.activeRenderer);
    if (process.argv.includes("--check")) return await check(page);
    const info = await page.evaluate(() => [document.querySelector("#goi").dataset.activeRenderer,crossOriginIsolated]);
    console.log(JSON.stringify({version:browser.version(),info,report:await page.evaluate(measure),requests},null,2));
  } finally {
    await browser?.close();
    server.close();
    fs.rmSync(dir,{recursive:true,force:true});
  }
}
main().catch(e => {console.error(e);process.exitCode=1});
