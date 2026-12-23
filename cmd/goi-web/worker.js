// Appended to the matching wasm_exec.js for apps that import goi/worker.
// The same URL can be loaded as a same-origin classic worker, including offline.
if (typeof DedicatedWorkerGlobalScope !== "undefined" && self instanceof DedicatedWorkerGlobalScope) {
  self.onmessage = async ({data: module}) => {
    self.onmessage = null;
    self.__goiWorkerMode = true;
    try {
      const go = new Go();
      const app = await WebAssembly.instantiate(module, go.importObject);
      await go.run(app);
      self.postMessage({kind: "exit"});
    } catch (error) {
      self.postMessage({kind: "exit", error: String(error)});
    }
  };
}
