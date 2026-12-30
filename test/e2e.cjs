// Drives the server version in a browser through nginx, on a sub-path.
// Usage: node test/e2e.cjs URL [screenshot folder]
const { chromium } = require("playwright");
const [url, shots] = process.argv.slice(2);
const fail = (m) => { throw new Error(m); };
const expect = (what, ok) => { console.log((ok ? "ok    " : "FAIL  ") + what); if (!ok) fail(what); };

(async () => {
  const browser = await chromium.launch();
  const ctx = await browser.newContext({ viewport: { width: 1200, height: 900 }, deviceScaleFactor: 2 });
  const page = await ctx.newPage();
  const requests = [], problems = [];
  // A grey square stands in for map images, so tests do not load OSM's servers.
  const tile = Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mM8c+bMfwAHfgMeVBPdOwAAAABJRU5ErkJggg==", "base64");
  if (!process.env.REAL_TILES) await ctx.route("https://tile.openstreetmap.org/**", (r) => r.fulfill({ contentType: "image/png", body: tile }));
  ctx.on("request", (r) => requests.push({ method: r.method(), url: r.url(), body: r.postData() }));
  page.on("pageerror", (e) => problems.push(String(e)));
  page.on("console", (m) => m.type() === "error" && problems.push(m.text()));

  await page.goto(url);
  await page.waitForSelector("html[data-ready]");
  const words = async () => (await page.locator("#encode-out .words li").allTextContents()).join(" ");
  const encode = async () => { await page.click("#encode .main"); await page.waitForFunction(() => !document.querySelector("#encode .main").disabled); };

  await page.fill("#coord", "31U DQ 48250 11951");
  await encode();
  expect("MGRS is detected", (await page.textContent("#encode-out")).includes("Read as MGRS"));
  await page.fill("#coord", "48.8583701, 2.2944813");
  await encode();
  const plain = await words();
  expect("words: " + plain, plain === "unrivaled spirits undercoat energetic flaccid playtime");
  expect("no map request before asking", !requests.some((r) => r.url.includes("openstreetmap")));

  await page.click("#show-map");
  await page.waitForSelector("#map .leaflet-tile-loaded");
  await page.waitForTimeout(500);
  expect("marker shown", (await page.locator("#map path.leaflet-interactive, #map svg path").count()) >= 2);
  if (shots) await page.screenshot({ path: shots + "/desktop.png", fullPage: true });

  await page.check("#protect");
  expect("changing the protection removes the old words", (await words()) === "");
  await page.fill("#pass-enc", "hunter2 zebra");
  await encode();
  const secret = await words();
  expect("protected words differ", secret !== plain && secret.split(" ").length === 6);
  await page.fill("#words", secret);
  await page.waitForSelector("#pass-dec-box:not([hidden])");
  expect("self-check passes without the password", (await page.textContent("#check")).includes("no errors found"));
  const decode = async (p) => {
    await page.fill("#pass-dec", p);
    await page.click("#decode .main");
    await page.waitForFunction(() => !document.querySelector("#decode .main").disabled);
    return page.textContent("#decode-out .big");
  };
  expect("right password", (await decode("hunter2 zebra")) === "48.8583688, 2.2944812");
  const decoy = await decode("hunter2 zebrb");
  expect("wrong password gives a decoy: " + decoy, !decoy.startsWith("48.858"));

  await page.fill("#words", plain.replace("undercoat", "undrcoat"));
  expect("an edit removes the old result", (await page.locator("#decode-out .big").count()) === 0);
  await page.waitForSelector("#check .fixes button");
  expect("typo named", (await page.textContent("#check")).includes("undrcoat"));
  if (shots) await page.screenshot({ path: shots + "/typo.png", fullPage: true });
  await page.click("#check .fixes button");
  await page.waitForSelector("#check.ok");
  expect("typo repaired", (await page.inputValue("#words")) === plain);
  await page.press("#words", "Enter");
  await page.waitForFunction(() => document.querySelector("#decode-out .big")?.textContent.startsWith("48.858"));

  const before = requests.length;
  await require("./predict.cjs")(page, expect, (n) => shots && page.screenshot({ path: `${shots}/${n}.png`, fullPage: true }));
  expect("typing sends nothing", requests.length === before);

  await page.uncheck("#protect");
  await page.locator("#map").click({ position: { x: 60, y: 60 } });
  await page.waitForFunction((o) => document.querySelector("#coord").value !== o, "48.8583701, 2.2944813");
  expect("map click fills the coordinate", /^-?\d+\.\d{7}, -?\d+\.\d{7}$/.test(await page.inputValue("#coord")));

  const base = new URL(url);
  const own = requests.filter((r) => new URL(r.url).host === base.host);
  expect("only plain GETs of fixed files", own.every((r) => r.method === "GET" && !r.body && !r.url.includes("?") && r.url.startsWith(url)));
  const all = JSON.stringify(requests);
  for (const s of ["48.858", "2.2944", "hunter2", ...plain.split(" "), ...secret.split(" ")]) if (all.includes(s)) fail("leaked: " + s);
  expect("no coordinate, word or password left the browser", true);
  expect("no browser errors " + problems.join("; "), problems.length === 0);

  await page.setViewportSize({ width: 375, height: 800 });
  await page.evaluate(() => document.querySelectorAll("details").forEach((d) => (d.open = true)));
  expect("fits a phone", await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
  if (shots) {
    await page.emulateMedia({ colorScheme: "dark" });
    await page.click("#words");
    await page.fill("#words", "unrivaled spirits under");
    await page.waitForSelector("#matches [role=option]");
    await page.waitForTimeout(500);
    await page.screenshot({ path: shots + "/phone-dark.png", fullPage: true }); }
  await browser.close();
})().catch((e) => { console.error(e.message); process.exit(1); });
