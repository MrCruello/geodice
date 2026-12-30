"use strict";
// Runs the Go core as WebAssembly, away from the page so that the slow
// password step does not freeze it.
importScripts("wasm_exec.js");
const ready = (async () => {
  const go = new Go();
  const res = await fetch("geodice.wasm");
  if (!res.ok) throw new Error(`the program file could not be loaded (${res.status})`);
  const { instance } = await WebAssembly.instantiate(await res.arrayBuffer(), go.importObject);
  go.run(instance);
})();
ready.catch((e) => postMessage({ fatal: "geodice could not start: " + e.message }));
onmessage = async (e) => {
  await ready;
  postMessage({ id: e.data.id, output: geodiceCall(e.data.method, e.data.input) });
};
