self.onmessage = async ({ data }) => {
  try {
    self.source = data.source;
    self.testOnly = data.testOnly;
    self.effectsOnly = data.effectsOnly;
    self.checkOnly = data.checkOnly;
    self.lintEnabled = data.lintEnabled;
    self.strictEnabled = data.strictEnabled;
    self.contractsEnabled = data.contractsEnabled !== false;
    const go = createRuntime();
    const decoder = new TextDecoder();
    let remaining = 64 * 1024;
    let writes = 0;
    let buffer = '';
    let diagnostics = '';
    const diagnosticDecoder = new TextDecoder();
    const flush = () => {
      if (buffer) postMessage({ text: buffer });
      buffer = '';
    };
    // Go routes both stdout and stderr through the browser fs shim. Batch
    // small writes so a printing loop can't flood the UI's message queue.
    fs.writeSync = (fd, bytes) => {
      if (fd === 2) diagnostics += diagnosticDecoder.decode(bytes.subarray(0, remaining), { stream: true });
      buffer += decoder.decode(bytes.subarray(0, remaining), { stream: true });
      remaining -= bytes.length;
      if (remaining < 0) {
        flush();
        throw new Error('Output exceeded 64 KiB.');
      }
      if (++writes <= 32 || buffer.length >= 4096) flush();
      return bytes.length;
    };
    go.exit = code => {
      flush();
      postMessage({ code, diagnostics: diagnostics + diagnosticDecoder.decode() });
    };
    await go.run(await WebAssembly.instantiate(data.module, go.importObject));
  } catch (error) {
    postMessage({ error: error.message });
  }
};
