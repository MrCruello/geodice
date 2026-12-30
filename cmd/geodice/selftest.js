// geodice.exe --self-test FILE uses the real window like a person would,
// writes what happened to FILE, stays open for ten seconds and closes.
(() => {
  const $ = (id) => document.getElementById(id);
  const log = [];
  const until = async (what, test) => {
    for (let i = 0; i < 300; i++) {
      const v = test();
      if (v) return v;
      await new Promise((r) => setTimeout(r, 50));
    }
    throw new Error("timed out: " + what);
  };
  const expect = (what, ok) => {
    log.push((ok ? "ok    " : "FAIL  ") + what);
    if (!ok) throw new Error(what);
  };
  const words = () => [...document.querySelectorAll("#encode-out .words li")].map((e) => e.textContent).join(" ");

  async function test() {
    await until("start", () => document.documentElement?.dataset.ready);
    expect("no startup error", $("fatal").hidden);
    expect("the window fits the screen", outerWidth <= screen.width && outerHeight <= screen.height);
    expect("no map", $("map-section").hidden);
    $("coord").value = "48.8583701, 2.2944813";
    $("encode").requestSubmit();
    await until("words", words);
    expect("encode: " + words(), words() === "unrivaled spirits undercoat energetic flaccid playtime");

    const plain = words();
    $("protect").click();
    $("pass-enc").value = "self test";
    $("encode").requestSubmit();
    await until("protected words", () => words() && words() !== plain);
    $("words").value = words();
    $("decode").requestSubmit();
    await until("password question", () => !$("pass-dec-box").hidden && !$("decode").querySelector(".main").disabled);
    $("pass-dec").value = "self test";
    $("decode").requestSubmit();
    const found = await until("place", () => document.querySelector("#decode-out .big")?.textContent);
    expect("protected round trip: " + found, found === "48.8583688, 2.2944812");

    $("words").value = "spirits unrivaled undercoat energetic flaccid playtime";
    $("words").dispatchEvent(new Event("input", { bubbles: true }));
    expect("an edit removes the old result", !document.querySelector("#decode-out .big"));
    const fix = await until("suggestion", () => document.querySelector("#check .fixes button")?.textContent);
    expect("swapped words caught", fix.startsWith(plain));

    $("words").focus();
    $("words").value = "unrivaled spiri";
    $("words").setSelectionRange(15, 15);
    $("words").dispatchEvent(new Event("input", { bubbles: true }));
    const match = await until("prediction", () => [...document.querySelectorAll("#matches [role=option]")].find((e) => e.textContent === "spirits"));
    match.click();
    expect("word prediction", $("words").value === "unrivaled spirits ");

    let blocked = false;
    try {
      await fetch("https://www.example.com/", { mode: "no-cors" });
    } catch {
      blocked = true;
    }
    expect("network requests are blocked", blocked);
  }
  test().then(() => true, (e) => (log.push("FAIL  " + e.message), false)).then(async (ok) => {
    await geodiceReport(ok, log.join("\n") + "\n");
    setTimeout(geodiceQuit, 10000);
  });
})();
