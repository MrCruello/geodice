// Opens the single-file versions straight from disk, like a double click.
// Usage: node test/html.cjs DIST_FOLDER [chromium|firefox] [screenshot folder]
const fs = require("fs"), http = require("http"), path = require("path");
const { pathToFileURL } = require("url");
const playwright = require("playwright");
const [dist, engine = "chromium", shots] = process.argv.slice(2);
const vectors = JSON.parse(fs.readFileSync(path.join(__dirname, "../internal/app/testdata/vectors.json")));
const expect = (what, ok) => { console.log((ok ? "ok    " : "FAIL  ") + what); if (!ok) throw new Error(what); };
const PLAIN = "unrivaled spirits undercoat energetic flaccid playtime";
const tile = Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mM8c+bMfwAHfgMeVBPdOwAAAABJRU5ErkJggg==", "base64");

(async () => {
  const browser = await playwright[engine].launch();
  const open = async (url, tiles) => {
    const page = await (await browser.newContext({ viewport: { width: 1200, height: 900 } })).newPage();
    page.net = []; page.problems = [];
    page.on("request", (r) => /^https?:/.test(r.url()) && page.net.push(r.url()));
    page.on("pageerror", (e) => page.problems.push(String(e)));
    await page.route("https://tile.openstreetmap.org/**", (r) => tiles ? r.fulfill({ contentType: "image/png", body: tile }) : r.fulfill({ status: 403 }));
    await page.goto(url);
    await page.waitForSelector("html[data-ready]");
    expect("started without error", await page.locator("#fatal").isHidden());
    return page;
  };
  const press = async (page, form) => { await page.click(`#${form} .main`); await page.waitForFunction((f) => !document.querySelector(`#${f} .main`).disabled, form); };
  const words = async (page) => (await page.locator("#encode-out .words li").allTextContents()).join(" ");

  for (const name of ["geodice.html", "geodice-map.html"]) {
    console.log(`-- ${name} from disk, ${engine}`);
    const page = await open(pathToFileURL(path.resolve(dist, name)).href, false);
    for (const v of vectors) {
      if (!v.Password) {
        await page.fill("#coord", `${v.Lat}, ${v.Lon}`);
        await press(page, "encode");
        if ((await words(page)) !== v.Words) expect(`vector ${v.Words}`, false);
      }
      await page.fill("#words", v.Words);
      await page.waitForSelector("#check.ok");
      if (v.Password) await page.fill("#pass-dec", v.Password);
      await press(page, "decode");
      const [lat] = (await page.textContent("#decode-out .big")).split(", ").map(Number);
      if (Math.abs(lat - v.Lat) > 0.00001) expect(`vector ${v.Words}: ${lat}`, false);
    }
    expect(`all ${vectors.length} vectors match`, true);
    await page.fill("#words", PLAIN.replace("undercoat", "undrcoat"));
    await page.click("#check .fixes button");
    await page.waitForSelector("#check.ok");
    expect("typo repaired", (await page.inputValue("#words")) === PLAIN);
    await require("./predict.cjs")(page, expect);
    expect("phone-only buttons hidden", await page.locator("#locate-box").isHidden());
    expect("no network request", page.net.length === 0);
    if (name === "geodice.html") {
      expect("no map", await page.locator("#map-section").isHidden());
      const blocked = await page.evaluate(() => fetch("https://www.example.com/", { mode: "no-cors" }).then(() => false, () => true));
      expect("requests are forbidden", blocked);
    } else {
      await page.click("#show-map");
      await page.waitForSelector("#map-error:not([hidden])");
      expect("refused map images are explained", (await page.textContent("#map-error")).includes("straight from a disk"));
      expect("only map images were requested", page.net.length > 0 && page.net.every((u) => u.startsWith("https://tile.openstreetmap.org/")));
    }
    expect("no errors " + page.problems.join("; "), page.problems.length === 0);
    await page.setViewportSize({ width: 375, height: 800 });
    expect("fits a phone", await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
  }

  console.log(`-- geodice-map.html from a website, ${engine}`);
  const file = fs.readFileSync(path.join(dist, "geodice-map.html"));
  const srv = http.createServer((q, s) => { s.setHeader("Content-Type", "text/html"); s.end(q.url === "/" ? file : ""); }).listen(0, "127.0.0.1");
  await new Promise((r) => srv.once("listening", r));
  const page = await open(`http://127.0.0.1:${srv.address().port}/`, true);
  await page.fill("#coord", "48.8583701, 2.2944813");
  await press(page, "encode");
  await page.click("#show-map");
  await page.waitForSelector("#map .leaflet-tile-loaded");
  expect("map and marker shown", (await page.locator("#map svg path").count()) >= 2 && await page.locator("#map-error").isHidden());
  expect("no errors " + page.problems.join("; "), page.problems.length === 0);
  if (shots) await page.screenshot({ path: `${shots}/html-map-${engine}.png` });
  srv.close();
  await browser.close();
})().catch((e) => { console.error(e.message); process.exit(1); });
