// From the repo root, with Playwright available and port 8080 free.
const {chromium} = require("playwright");
const {execFileSync, spawn} = require("node:child_process");
const {once} = require("node:events");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");

async function check(browser, dir, hash) {
  const tool = path.join(dir, "goi-web");
  const pkg = hash ? path.join(dir, "hash.go") : "./examples/router";
  if (hash) {
    const src = fs.readFileSync("examples/router/main.go", "utf8");
    fs.writeFileSync(pkg, src.replace("nav.LinkOrigin =", "nav.Hash = true\nnav.LinkOrigin ="));
  }
  const server = spawn(tool, ["-o", path.join(dir, "web"), "-serve",
    ...(hash ? [] : ["-routes", "/app/", "-pwa"]), pkg], {stdio:["ignore","pipe","inherit"]});
  const exit = once(server, "exit");
  const context = await browser.newContext();
  try {
    await new Promise((resolve, reject) => {
      server.stdout.on("data", data => { if (data.toString().includes("Serving ")) resolve(); });
      exit.then(() => reject(Error("goi-web exited before serving")));
    });
    const page = await context.newPage();
    page.setDefaultTimeout(8000);
    const errors = [];
    page.on("pageerror", e => errors.push(e.message));
    const base = "http://127.0.0.1:8080/" + (hash ? "#" : "app/");
    const at = async route => {
      await page.waitForFunction(route => document.title === "Routes: " + route, route);
      assert.equal(page.url(), base + route.slice(hash ? 0 : 1));
    };
    const click = y => page.mouse.click(100, y);
    await page.goto(base);
    await at("/dashboard");
    await click(130);
    await at("/profile");
    await click(175);
    await at("/movies/42?tab=cast");
    const count = await page.evaluate(() => history.length);
    await click(407);
    await at("/movies/42?tab=overview");
    assert.equal(await page.evaluate(() => history.length), count);
    await page.reload();
    await at("/movies/42?tab=overview");
    await click(220);
    await at("/profile");
    await page.goForward();
    await at("/movies/42?tab=overview");
    await page.goBack();
    await at("/profile");
    await click(270);
    await at("/movies/42?tab=overview");
    // The browser moves before popstate. A veto should undo that step
    // and leave both the URL and the original visit intact.
    await click(315);
    await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve))));
    await page.evaluate(() => {
      window.pops = 0;
      addEventListener("popstate", () => window.pops++);
      history.back();
    });
    await page.waitForFunction(() => window.pops === 2);
    await at("/movies/42?tab=overview");
    await click(315);
    const tab = context.waitForEvent("page");
    await page.mouse.click(100, 130, {button:"middle"});
    const other = await tab;
    await other.waitForFunction(() => document.title === "Routes: /profile");
    await other.close();
    await at("/movies/42?tab=overview");
    if (hash) {
      await page.evaluate(() => location.hash = "/movies/88");
      await at("/movies/88");
    } else {
      await page.evaluate(() => navigator.serviceWorker.ready.then(() => true));
      await context.setOffline(true);
      await page.reload();
      await at("/movies/42?tab=overview");
      await context.setOffline(false);
      const old = await page.evaluate(async () => {
        await caches.open("unrelated");
        return (await caches.keys()).find(k => k.startsWith("goi:"));
      });
      assert.ok(old);
      execFileSync(tool, ["-o", path.join(dir, "web"), "-routes", "/app/", "-pwa", "-name", "Updated routes", pkg]);
      await page.evaluate(async () => (await navigator.serviceWorker.ready).update().then(() => true));
      await page.waitForFunction(async () => !!(await navigator.serviceWorker.ready).waiting);
      await page.close();
      const next = await context.newPage();
      next.setDefaultTimeout(10000);
      await next.goto(base);
      await next.waitForFunction(async previous => !(await caches.keys()).includes(previous), old);
      assert.ok(await next.evaluate(() => caches.has("unrelated")));
      await context.setOffline(true);
      await next.reload();
      await next.waitForFunction(() => document.title === "Routes: /dashboard");
      assert.equal(await next.evaluate(async () => (await (await fetch("app.webmanifest")).json()).name), "Updated routes");
    }
    assert.deepEqual(errors, []);
    console.log(hash ? "Hash routes passed" : "Path routes and offline reload passed");
  } finally {
    await context.close();
    server.kill();
    await exit;
  }
}

(async () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "goi-router-"));
  const browser = await chromium.launch({executablePath:process.env.CHROMIUM || undefined});
  try {
    execFileSync("go", ["build", "-o", path.join(dir,"goi-web"), "./cmd/goi-web"]);
    await check(browser, dir, false);
    await check(browser, dir, true);
  } finally {
    await browser.close();
    fs.rmSync(dir, {recursive:true, force:true});
  }
})().catch(err => { console.error(err); process.exitCode = 1; });
