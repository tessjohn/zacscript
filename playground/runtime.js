function createRuntime() {
  const go = new Go();
  // Go calls this hook after growing linear memory. A single growth can
  // overshoot the budget before we can interrupt the worker.
  const imports = go.importObject.gojs;
  const reset = imports['runtime.resetMemoryDataView'];
  imports['runtime.resetMemoryDataView'] = sp => {
    reset(sp);
    if (go.mem.byteLength > 64 * 1024 * 1024) throw new Error('WASM memory exceeded 64 MiB.');
  };
  return go;
}
