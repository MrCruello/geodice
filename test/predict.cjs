// Uses word prediction like a person would: real key presses and clicks.
const PLAIN = "unrivaled spirits undercoat energetic flaccid playtime";

module.exports = async (page, expect, shot = async () => {}) => {
  const text = () => page.inputValue("#words");
  const offered = () => page.locator("#matches [role=option]").allTextContents();
  const first = (w) => page.waitForFunction((w) => document.querySelector("#matches [role=option]")?.textContent === w, w);
  const none = () => page.waitForSelector("#matches", { state: "hidden" });
  const type = (t) => page.keyboard.type(t, { delay: 20 });
  const press = (k) => page.keyboard.press(k);
  const clear = async () => { await page.fill("#words", ""); await none(); };

  await page.fill("#words", "");
  await page.click("#words");
  await type("u");
  await page.waitForTimeout(300);
  expect("one letter offers nothing", (await offered()).length === 0);
  await type("n");
  await page.waitForSelector("#matches [role=option]");
  expect("two letters offer six words", (await offered()).length === 6 && (await offered()).every((w) => w.startsWith("un")));
  await page.waitForFunction(() => document.querySelector("#check").textContent === "Word 1 of 6");
  expect("an unfinished word is not called an error", !(await page.getAttribute("#check", "class")).includes("bad"));
  await type("riv");
  await first("unrivaled");
  await press("Tab");
  expect("Tab completes the word", (await text()) === "unrivaled ");
  await none();

  await type("spiri");
  await first("spirited");
  expect("the counter follows", (await page.textContent("#check")) === "Word 2 of 6");
  const all = await offered();
  await press("ArrowDown");
  expect("the arrow key moves the choice", (await page.textContent("#matches [aria-selected=true]")) === all[1]);
  await press("ArrowUp");
  await press("ArrowUp");
  expect("and wraps around", (await page.textContent("#matches [aria-selected=true]")) === all.at(-1));
  while ((await page.textContent("#matches [aria-selected=true]")) !== "spirits") await press("ArrowDown");
  await shot("predict");
  await press("Enter");
  expect("Enter takes a word chosen with the arrows", (await text()) === "unrivaled spirits ");

  await type("undrcoa");
  await first("undercoat");
  await page.click("#matches [role=option]");
  expect("a click repairs a mistyped word", (await text()) === "unrivaled spirits undercoat ");
  expect("the cursor stays in the field", await page.evaluate(() => document.activeElement.id === "words"));

  await type("energeti");
  await first("energetic");
  await press("Escape");
  await none();
  await type("c flacci");
  await first("flaccid");
  await press("Tab");
  // Faster than the prediction can answer.
  await page.evaluate(() => {
    const f = document.getElementById("words");
    f.setRangeText("playti", f.value.length, f.value.length, "end");
    f.dispatchEvent(new Event("input", { bubbles: true }));
    f.dispatchEvent(new KeyboardEvent("keydown", { key: "Tab", bubbles: true, cancelable: true }));
  });
  await page.waitForFunction((w) => document.querySelector("#words").value === w, PLAIN);
  expect("a whole code by prediction, also when typing fast", true);
  await page.waitForSelector("#check.ok");
  await none();
  await press("Enter");
  await page.waitForFunction(() => document.querySelector("#decode-out .big")?.textContent === "48.8583688, 2.2944812");
  expect("Enter finds the place", true);
  await press("Tab");
  expect("Tab moves on when nothing is offered", await page.evaluate(() => document.activeElement.id !== "words"));

  await page.fill("#words", "unrivaled spi energetic");
  await page.evaluate(() => document.getElementById("words").setSelectionRange(13, 13));
  await first("spider");
  await type("rits");
  await none();
  await page.fill("#words", "unrivaled spirit energetic");
  await page.evaluate(() => document.getElementById("words").setSelectionRange(16, 16));
  await first("spirited");
  await press("Tab");
  expect("a word in the middle is replaced", (await text()) === "unrivaled spirited energetic");

  // The check word is not given away: a wrong word before it changes nothing.
  const last = async (five) => { await clear(); await type(five + " pl"); await page.waitForSelector("#matches [role=option]"); return (await offered()).join(); };
  expect("the last word is not guessed", (await last("unrivaled spirits undercoat energetic flaccid")) === (await last("unrivaled spirits undercoat energetic zoom")));
  await page.locator("#coord").focus();
  await page.waitForSelector("#check.bad");
  await none();
  expect("leaving the field runs the full check", true);
  await clear();
};
