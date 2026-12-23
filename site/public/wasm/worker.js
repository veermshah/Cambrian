// Runs the Go simulator (cmd/sim-wasm) off the main thread. The page sends
// a seed; this answers with { epoch } after each simulated day, then
// { bundle } or { error }.
importScripts("/wasm/wasm_exec.js");

const ready = new Promise((resolve, reject) => {
  self.cambrianReady = resolve;
  (async () => {
    const res = await fetch("/wasm/sim.wasm.gz");
    if (!res.ok) throw new Error(`the simulator did not download (${res.status})`);
    // Some servers unpack .gz files on the way; look at the bytes, not the name.
    let bytes = new Uint8Array(await res.arrayBuffer());
    if (bytes[0] === 0x1f && bytes[1] === 0x8b) {
      const unzipped = new Blob([bytes]).stream().pipeThrough(new DecompressionStream("gzip"));
      bytes = new Uint8Array(await new Response(unzipped).arrayBuffer());
    }
    const go = new Go();
    const { instance } = await WebAssembly.instantiate(bytes, go.importObject);
    go.run(instance);
  })().catch(reject);
});

self.onmessage = async ({ data }) => {
  try {
    await ready;
    self.postMessage({ epoch: 0 });
    const json = await self.cambrianRun(data.seed, (epoch) => self.postMessage({ epoch }));
    self.postMessage({ bundle: JSON.parse(json) });
  } catch (e) {
    self.postMessage({ error: String(e?.message ?? e) });
  }
};
