"use strict";
// The worker of the single-file versions. wasm_exec.js is placed before it,
// and the page sends the WebAssembly program as the first message.
let start, failed;
const ready = new Promise((resolve, reject) => ([start, failed] = [resolve, reject]));
ready.catch((e) => postMessage({ fatal: "geodice could not start: " + e.message }));
onmessage = async (e) => {
  if (e.data.wasm) {
    try {
      const go = new Go();
      const { instance } = await WebAssembly.instantiate(e.data.wasm, go.importObject);
      go.run(instance);
      start();
    } catch (err) {
      failed(err);
    }
    return;
  }
  await ready;
  postMessage({ id: e.data.id, output: geodiceCall(e.data.method, e.data.input) });
};
