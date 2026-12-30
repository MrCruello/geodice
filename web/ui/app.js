"use strict";
(() => {
  const $ = (id) => document.getElementById(id);
  const meta = (name) => document.querySelector(`meta[name="${name}"]`)?.content || "";

  // Browser engines from before the end of 2020 lack this.
  if (!Element.prototype.replaceChildren) {
    Element.prototype.replaceChildren = function (...nodes) {
      this.textContent = "";
      this.append(...nodes);
    };
  }

  // ---- Calls into the Go core: bound directly in the desktop app, otherwise
  // in a WebAssembly worker. The single-file versions carry the core inside
  // the page; the server version loads it from fixed files.
  const desktop = typeof window.geodiceCall === "function";
  const embedded = !!$("core-wasm");
  const android = window.geodiceAndroid;
  let send;
  if (desktop) {
    send = (method, input) => window.geodiceCall(method, input);
  } else if (embedded && !(window.DecompressionStream && window.WebAssembly && window.Worker)) {
    send = () => Promise.reject(new Error("this browser is too old. Please update it, or use another one."));
  } else {
    const worker = embedded ? embeddedWorker() : new Worker("worker.js");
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
  function embeddedWorker() {
    const code = new Blob([$("core-js").textContent], { type: "text/javascript" });
    const w = new Worker(URL.createObjectURL(code));
    (async () => {
      const packed = Uint8Array.from(atob($("core-wasm").textContent.trim()), (c) => c.charCodeAt(0));
      const wasm = await new Response(new Blob([packed]).stream().pipeThrough(new DecompressionStream("gzip"))).arrayBuffer();
      w.postMessage({ wasm }, [wasm]);
    })().catch((e) => fatal("geodice could not start: " + e.message));
    return w;
  }
  const call = async (method, input = {}) => JSON.parse(await send(method, JSON.stringify(input)));

  function fatal(message) {
    $("starting").hidden = true;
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
        el("div", { className: "actions" }, copyButton(p.words, "Copy words"), ...mapsButton(p.place)),
        el("p", { className: "hint", textContent: `Read as ${p.detected}. ` + (p.protected
          ? "Protected: the password is needed to find the place."
          : "Not protected: anyone can turn these words back into the place.") }),
        ...p.warnings.map((w) => note(w)), placeView(p.place));
      showOnMap(p.place);
    });
  };

  // ---- Word prediction, for the word at the cursor. Only its own letters
  // count: the last word follows from the other five, so completing it from
  // them would hide a mistake from the self-check.
  const field = $("words");
  let matches = null, chosen = 0, moved = false, predictRun = 0, predicting = null, predictedFor = "";
  const typing = () => document.activeElement === field;
  const state = () => `${field.selectionStart},${field.selectionEnd},${field.value}`;
  const suggest = async () => (await call("suggest", { words: field.value, cursor: field.selectionStart })).ok;

  function hideMatches() {
    predictRun++;
    predicting = matches = null;
    $("matches").hidden = true;
    $("matches").replaceChildren();
    $("predict-hint").hidden = false;
    $("predict-count").textContent = "";
    field.removeAttribute("aria-activedescendant");
  }
  function predict() {
    if (state() === predictedFor) return predicting;
    predictedFor = typing() ? state() : "";
    if (!typing() || field.selectionStart !== field.selectionEnd) return hideMatches();
    const run = ++predictRun;
    predicting = suggest().then((r) => {
      if (run !== predictRun) return; // edited in the meantime
      progress(r);
      if (!r.words.length) return hideMatches();
      predicting = null;
      matches = r;
      moved = false;
      $("matches").replaceChildren(...r.words.map((w, i) => {
        const o = el("div", { id: "match-" + i, textContent: w });
        o.setAttribute("role", "option");
        o.onclick = () => accept(i);
        return o;
      }));
      $("matches").hidden = false;
      $("matches").scrollLeft = 0;
      $("predict-hint").hidden = true;
      $("predict-count").textContent = `${r.words.length} matching word${r.words.length > 1 ? "s" : ""}, Tab to choose ${r.words[0]}`;
      choose(0);
    });
    return predicting;
  }
  function choose(i) {
    chosen = i;
    [...$("matches").children].forEach((o, j) => o.setAttribute("aria-selected", j === i));
    if (moved) {
      field.setAttribute("aria-activedescendant", "match-" + i);
      $("matches").children[i].scrollIntoView({ block: "nearest", inline: "nearest" });
    } else {
      field.removeAttribute("aria-activedescendant");
    }
  }
  function accept(i) {
    const { words, start, end, position } = matches;
    const last = end === field.value.length;
    hideMatches();
    field.setRangeText(words[i] + (last && position < 6 ? " " : ""), start, end, "end");
    field.dispatchEvent(new Event("input", { bubbles: true }));
  }
  // Keep the cursor, and a phone's keyboard, in the text field.
  $("matches").onmousedown = (e) => e.preventDefault();
  document.addEventListener("selectionchange", () => typing() && predict());

  // ---- Words to coordinate. The self-check runs while typing.
  let checkTimer, checkRun = 0, unfinished = false;
  field.oninput = () => {
    checkRun++; // an answer about the old text would be wrong now
    predict();
    clearTimeout(checkTimer);
    checkTimer = setTimeout(() => check(), 250);
  };
  field.onblur = (e) => {
    hideMatches();
    predictedFor = "";
    if (!unfinished || e.relatedTarget === $("decode").querySelector(".main")) return;
    clearTimeout(checkTimer);
    checkTimer = setTimeout(() => check(true), 250); // not while a button is being pressed
  };
  // Shows how far the typing is, and reports whether it is still going on.
  function progress(s) {
    if (!s.count || (!s.typing && s.count >= 6)) return false;
    unfinished = true;
    $("pass-dec-box").hidden = true;
    $("check").className = "status";
    $("check").textContent = s.typing ? `Word ${s.position} of 6` : `${s.count} of 6 words` +
      (s.count === 5 ? ". Put a ? where a word is missing to recover it." : "");
    return true;
  }
  async function check(finished = !typing()) {
    const run = ++checkRun;
    const box = $("check");
    const words = field.value;
    unfinished = false;
    if (!finished && words.trim()) {
      // Half a word is not a mistake yet.
      const s = await suggest();
      if (run !== checkRun) return;
      if (progress(s)) return;
    }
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
          field.value = s.words;
          hideMatches();
          clearDecode();
          check(true);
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
      hideMatches();
      await check(true);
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
          el("div", { className: "actions" }, copyButton(p.place.formats.dd, "Copy coordinate"), ...mapsButton(p.place))),
        ...p.warnings.map((w) => note(w)), placeView(p.place));
      showOnMap(p.place);
    });
  };
  field.onkeydown = (e) => {
    if (e.isComposing || e.ctrlKey || e.altKey || e.metaKey) return;
    if (e.key === "Tab" && !e.shiftKey && predicting) {
      // Typed faster than the answer: take the word as soon as it is known.
      e.preventDefault();
      predicting.then(() => matches ? accept(0) : $("decode").querySelector(".main").focus());
      return;
    }
    if (matches && !e.shiftKey) {
      const step = { ArrowDown: 1, ArrowUp: -1 }[e.key];
      if (step) {
        e.preventDefault();
        const n = matches.words.length;
        const to = moved ? (chosen + step + n) % n : step > 0 ? Math.min(1, n - 1) : n - 1;
        moved = true;
        return choose(to);
      }
      if (e.key === "Tab" || (e.key === "Enter" && moved)) {
        e.preventDefault();
        return accept(chosen);
      }
      if (e.key === "Escape") {
        e.preventDefault();
        hideMatches();
        predictedFor = state();
        return;
      }
    }
    if (e.key === "Enter" && !e.shiftKey) {
      e.preventDefault();
      $("decode").requestSubmit();
    }
  };

  // ---- Android: position and maps app. The app itself has no internet access.
  function mapsButton(place) {
    if (!android) return [];
    const b = el("button", { type: "button", className: "quiet", textContent: "Open in maps app" });
    b.title = "Your maps app will receive this place";
    b.onclick = () => {
      if (!android.openMap(place.lat, place.lon)) b.textContent = "No maps app found";
    };
    return [b];
  }
  if (android) {
    $("locate-box").hidden = false;
    $("locate").onclick = () => {
      $("locate").disabled = true;
      $("locate-status").textContent = "Looking for your position…";
      android.locate();
    };
    // Called by the app with {lat, lon, accuracy, done} or {error}.
    window.geodiceLocation = (r) => {
      if (r.done || r.error) $("locate").disabled = false;
      if (r.error) return void ($("locate-status").textContent = r.error);
      const m = r.accuracy < 10 ? r.accuracy.toFixed(1) : Math.round(r.accuracy);
      if (!r.done) return void ($("locate-status").textContent = `Position known to about ${m} m, improving…`);
      $("coord").value = `${r.lat.toFixed(7)}, ${r.lon.toFixed(7)}`;
      $("format").value = "auto";
      clearEncode();
      $("locate-status").textContent = `Your phone reports this position as accurate to about ${m} m.` +
        (r.accuracy > 1 ? " The words mark one square metre, so the real spot may be several squares away." : "");
    };
  }

  // ---- Map (only where a tile address is set, and only after a click)
  const tileURL = desktop ? "" : meta("geodice-tiles");
  let map, layer, lastPlace;
  if (tileURL) {
    $("map-section").hidden = false;
    $("tile-host").textContent = new URL(tileURL.replace(/\{[^}]*\}/g, "0"), location.href).host;
  }
  $("mode").textContent = desktop || android
    ? "Offline version: this app makes no network connections."
    : embedded && !tileURL ? "Offline version: this page makes no network connections."
    : embedded ? "Everything is calculated in this page. Only map images are loaded, and only after you ask for them."
    : "Everything is calculated in this browser. Coordinates, words and passwords are not sent to the server.";

  $("show-map").onclick = async () => {
    $("show-map").disabled = true;
    if (embedded) {
      document.head.append(el("style", { textContent: $("leaflet-css").textContent }));
      document.head.append(el("script", { textContent: $("leaflet-js").textContent }));
    } else try {
      document.head.append(el("link", { rel: "stylesheet", href: "leaflet/leaflet.css" }));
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
    const tiles = L.tileLayer(tileURL, { maxZoom: 23, maxNativeZoom: 19, attribution: meta("geodice-attribution") }).addTo(map);
    let loaded = false;
    tiles.on("tileload", () => { loaded = true; $("map-error").hidden = true; });
    tiles.on("tileerror", () => {
      if (loaded) return;
      $("map-error").textContent = "The map images could not be loaded. " + (location.protocol === "file:"
        ? "The map service may refuse pages opened straight from a disk; it works when this file is on a website. The words are not affected."
        : "Check your connection. The words are not affected.");
      $("map-error").hidden = false;
    });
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
    $("starting").hidden = true;
    document.documentElement.dataset.ready = "true";
  })();
})();
