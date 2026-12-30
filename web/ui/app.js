"use strict";
(() => {
  const $ = (id) => document.getElementById(id);
  const meta = (name) => document.querySelector(`meta[name="${name}"]`)?.content || "";

  // ---- Calls into the Go core: bound directly in the desktop app, in a
  // WebAssembly worker in the browser. Nothing is sent to the server.
  const desktop = typeof window.geodiceCall === "function";
  let send;
  if (desktop) {
    send = (method, input) => window.geodiceCall(method, input);
  } else {
    const worker = new Worker("worker.js");
    const waiting = new Map();
    let next = 1;
    worker.onmessage = (e) => {
      if (e.data.fatal) return fatal(e.data.fatal);
      waiting.get(e.data.id)?.(e.data.output);
      waiting.delete(e.data.id);
    };
    worker.onerror = () => fatal("geodice could not start in this browser. WebAssembly support is needed.");
    send = (method, input) => new Promise((resolve) => {
      waiting.set(next, resolve);
      worker.postMessage({ id: next++, method, input });
    });
  }
  const call = async (method, input = {}) => JSON.parse(await send(method, JSON.stringify(input)));

  function fatal(message) {
    $("fatal").textContent = message;
    $("fatal").hidden = false;
  }

  // ---- Small helpers
  function el(tag, props = {}, ...children) {
    const e = Object.assign(document.createElement(tag), props);
    e.append(...children);
    return e;
  }
  const note = (text, error) => el("p", { className: error ? "note error" : "note", textContent: text });

  function die(n) {
    const pips = [[], [4], [2, 6], [2, 4, 6], [0, 2, 6, 8], [0, 2, 4, 6, 8], [0, 2, 3, 5, 6, 8]][n];
    const ns = "http://www.w3.org/2000/svg";
    const svg = document.createElementNS(ns, "svg");
    svg.setAttribute("viewBox", "0 0 24 24");
    svg.setAttribute("role", "img");
    svg.setAttribute("aria-label", `Word ${n}`);
    const add = (name, attrs) => {
      const s = document.createElementNS(ns, name);
      for (const k in attrs) s.setAttribute(k, attrs[k]);
      svg.append(s);
    };
    add("rect", { x: 1, y: 1, width: 22, height: 22, rx: 5, fill: "none", stroke: "currentColor", "stroke-width": 1.6 });
    for (const p of pips) add("circle", { cx: 6.5 + 5.5 * (p % 3), cy: 6.5 + 5.5 * Math.floor(p / 3), r: 1.9, fill: "currentColor" });
    return svg;
  }

  function copyButton(text, label = "Copy") {
    const b = el("button", { type: "button", className: "quiet", textContent: label });
    b.onclick = async () => {
      let done = false;
      try {
        await navigator.clipboard.writeText(text);
        done = true;
      } catch {
        // Pages without HTTPS, and the desktop window, may lack the clipboard API.
        const t = el("textarea", { value: text });
        document.body.append(t);
        t.select();
        done = document.execCommand("copy");
        t.remove();
      }
      b.textContent = done ? "Copied" : "Copy failed";
      setTimeout(() => (b.textContent = label), 1500);
    };
    return b;
  }

  let formats = [];
  function placeView(place) {
    const rows = formats.filter((f) => place.formats[f.id]).map((f) =>
      el("tr", {}, el("th", { scope: "row", textContent: f.name }),
        el("td", { textContent: place.formats[f.id] }), el("td", {}, copyButton(place.formats[f.id]))));
    return el("details", { className: "place", open: false },
      el("summary", { textContent: "This place in other formats" }), el("table", {}, el("tbody", {}, ...rows)));
  }

  function wordsView(words) {
    const list = el("ol", { className: "words" });
    words.split(" ").forEach((w, i) => list.append(el("li", {}, die(i + 1), w)));
    return list;
  }

  async function busy(form, work) {
    const b = form.querySelector(".main");
    if (b.disabled) return;
    const label = b.textContent;
    b.disabled = true;
    b.textContent = "Working…";
    try {
      await work();
    } catch (e) {
      fatal("Something went wrong: " + (e?.message || e));
    } finally {
      b.disabled = false;
      b.textContent = label;
    }
  }

  // A result must never stay next to an input it does not belong to.
  let encodeRun = 0, decodeRun = 0;
  const clearEncode = () => { encodeRun++; $("encode-out").replaceChildren(); };
  const clearDecode = () => { decodeRun++; $("decode-out").replaceChildren(); };
  $("encode").addEventListener("input", clearEncode);
  $("decode").addEventListener("input", clearDecode);

  // ---- Coordinate to words
  $("protect").onchange = () => {
    $("protect-box").hidden = !$("protect").checked;
    if ($("protect").checked) $("pass-enc").focus();
  };
  $("suggest-pass").onclick = async () => {
    $("pass-enc").value = (await call("passphrase")).ok;
    reveal("pass-enc", true);
    clearEncode();
  };
  function reveal(id, show) {
    $(id).type = show ? "text" : "password";
    document.querySelector(`[data-reveal="${id}"]`).textContent = show ? "Hide" : "Show";
  }
  for (const b of document.querySelectorAll("[data-reveal]")) {
    b.onclick = () => reveal(b.dataset.reveal, $(b.dataset.reveal).type === "password");
  }

  $("encode").onsubmit = (e) => {
    e.preventDefault();
    const out = $("encode-out");
    const password = $("protect").checked ? $("pass-enc").value : "";
    if ($("protect").checked && !password) {
      out.replaceChildren(note("Enter a password, or untick the protection.", true));
      $("pass-enc").focus();
      return;
    }
    return busy(e.target, async () => {
      const run = ++encodeRun;
      const r = await call("encode", { input: $("coord").value, format: $("format").value, password });
      if (run !== encodeRun) return; // edited in the meantime
      if (r.error) return out.replaceChildren(note(r.error.message, true));
      const p = r.ok;
      out.replaceChildren(wordsView(p.words),
        el("div", { className: "actions" }, copyButton(p.words, "Copy words")),
        el("p", { className: "hint", textContent: `Read as ${p.detected}. ` + (p.protected
          ? "Protected: the password is needed to find the place."
          : "Not protected: anyone can turn these words back into the place.") }),
        ...p.warnings.map((w) => note(w)), placeView(p.place));
      showOnMap(p.place);
    });
  };

  // ---- Words to coordinate. The self-check runs while typing.
  let checkTimer, checkRun = 0;
  $("words").oninput = () => {
    clearTimeout(checkTimer);
    checkTimer = setTimeout(check, 250);
  };
  async function check() {
    const run = ++checkRun;
    const box = $("check");
    const words = $("words").value;
    if (!words.trim()) {
      box.className = "status";
      box.replaceChildren();
      $("pass-dec-box").hidden = true;
      return;
    }
    const r = (await call("check", { words })).ok;
    if (run !== checkRun) return; // newer text is being checked
    $("pass-dec-box").hidden = !(r.ok && r.protected);
    if (r.ok) {
      box.className = "status ok";
      box.textContent = "✓ Self-check passed: no errors found." + (r.protected ? " A password is needed." : "");
      return;
    }
    box.className = "status bad";
    box.replaceChildren(...problemView(r.problem));
  }
  function problemView(p) {
    const parts = [el("div", { textContent: p.message })];
    for (const u of p.unknown || []) {
      if (u.similar.length) parts.push(el("div", { textContent: `Similar to “${u.word}”: ${u.similar.join(", ")}` }));
    }
    if (p.suggestions?.length) {
      parts.push(el("div", { textContent: "Did you mean this? Confirm with whoever gave you the words." }));
      parts.push(el("ul", { className: "fixes" }, ...p.suggestions.map((s) => {
        const b = el("button", { type: "button", className: "quiet" }, s.words, el("small", { textContent: s.reason }));
        b.onclick = () => {
          $("words").value = s.words;
          clearDecode();
          check();
        };
        return el("li", {}, b);
      })));
    }
    return parts;
  }

  $("decode").onsubmit = (e) => {
    e.preventDefault();
    return busy(e.target, async () => {
      const run = ++decodeRun;
      clearTimeout(checkTimer);
      await check();
      const out = $("decode-out");
      const password = $("pass-dec-box").hidden ? "" : $("pass-dec").value;
      const r = await call("decode", { words: $("words").value, password });
      if (run !== decodeRun) return; // edited in the meantime
      if (r.error) {
        out.replaceChildren(...(r.error.problem ? [] : [note(r.error.message, true)]));
        if (r.error.needsPassword) $("pass-dec").focus();
        return;
      }
      const p = r.ok;
      out.replaceChildren(
        el("div", { className: "place" }, el("p", { className: "big mono", textContent: p.place.formats.dd }),
          el("div", { className: "actions" }, copyButton(p.place.formats.dd, "Copy coordinate"))),
        ...p.warnings.map((w) => note(w)), placeView(p.place));
      showOnMap(p.place);
    });
  };
  $("words").onkeydown = (e) => {
    if (e.key === "Enter" && !e.shiftKey) {
      e.preventDefault();
      $("decode").requestSubmit();
    }
  };

  // ---- Map (server version only, and only after the visitor asks for it)
  const tileURL = desktop ? "" : meta("geodice-tiles");
  let map, layer, lastPlace;
  if (tileURL) {
    $("map-section").hidden = false;
    $("tile-host").textContent = new URL(tileURL.replace(/\{[^}]*\}/g, "0"), location.href).host;
  }
  $("mode").textContent = desktop
    ? "Offline version: this app makes no network connections."
    : "Everything is calculated in this browser. Coordinates, words and passwords are not sent to the server.";

  $("show-map").onclick = async () => {
    $("show-map").disabled = true;
    document.head.append(el("link", { rel: "stylesheet", href: "leaflet/leaflet.css" }));
    try {
      await new Promise((resolve, reject) =>
        document.head.append(el("script", { src: "leaflet/leaflet.js", onload: resolve, onerror: reject })));
    } catch {
      $("show-map").disabled = false;
      return fatal("The map could not be loaded.");
    }
    $("map-intro").hidden = true;
    $("map").hidden = $("map-hint").hidden = false;
    map = L.map("map", { worldCopyJump: true }).setView([20, 0], 2);
    map.attributionControl.setPrefix(false);
    L.tileLayer(tileURL, { maxZoom: 23, maxNativeZoom: 19, attribution: meta("geodice-attribution") }).addTo(map);
    map.on("click", (e) => {
      const p = e.latlng.wrap();
      $("coord").value = `${p.lat.toFixed(7)}, ${p.lng.toFixed(7)}`;
      $("format").value = "auto";
      $("encode").requestSubmit();
    });
    if (lastPlace) showOnMap(lastPlace);
  };

  function showOnMap(place) {
    lastPlace = place;
    if (!map) return;
    layer?.remove();
    const [s, w, n, e] = place.bounds;
    const color = "#c2330f";
    layer = L.layerGroup([
      L.rectangle([[s, w], [n, e]], { color, weight: 2, fillOpacity: 0.25, interactive: false }),
      L.circleMarker([place.lat, place.lon], { radius: 9, color, weight: 3, fill: false, interactive: false }),
    ]).addTo(map);
    const at = [place.lat, place.lon];
    if (map.getZoom() < 15 || !map.getBounds().contains(at)) map.setView(at, Math.max(map.getZoom(), 17));
  }

  // ---- Start
  (async () => {
    try {
      formats = (await call("formats")).ok;
      for (const f of formats) $("format").append(el("option", { value: f.id, textContent: `${f.name}, e.g. ${f.example}` }));
    } catch (e) {
      fatal("geodice could not start: " + (e?.message || e));
    }
    document.documentElement.dataset.ready = "true";
  })();
})();
