self.analysisOnly = true;
self.onunhandledrejection = () => postMessage(null);
self.onmessage = async ({ data }) => {
  if (!self.analyzeDraft) {
    const go = createRuntime();
    const instance = await WebAssembly.instantiate(data.module, go.importObject);
    // Go installs analyzeDraft before yielding to the worker's event loop.
    go.run(instance);
  }
  postMessage(self.analyzeDraft(data.source));
};
