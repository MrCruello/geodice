// Checks that the WebAssembly build follows the word format exactly.
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
const root = new URL("..", import.meta.url);
createRequire(import.meta.url)("../web/generated/wasm_exec.js");
const go = new globalThis.Go();
const { instance } = await WebAssembly.instantiate(readFileSync(new URL("web/generated/geodice.wasm", root)), go.importObject);
go.run(instance);
const call = (m, i) => JSON.parse(globalThis.geodiceCall(m, JSON.stringify(i)));
let failed = 0;
const vectors = JSON.parse(readFileSync(new URL("internal/app/testdata/vectors.json", root)));
for (const v of vectors) {
  const d = call("decode", { words: v.Words, password: v.Password });
  // Encoding is only repeatable without a password, as the salt is random.
  const again = call("encode", { input: d.ok.place.formats.dd });
  const direct = call("encode", { input: `${v.Lat}, ${v.Lon}` });
  const plain = vectors.find((o) => o.Cell === v.Cell && !o.Password);
  if (again.ok.words !== direct.ok.words || (plain && direct.ok.words !== plain.Words)) {
    failed++;
    console.error("mismatch", v, direct.ok.words);
  }
}
console.log(`${vectors.length - failed} of ${vectors.length} vectors match in WebAssembly`);
process.exit(failed ? 1 : 0);
