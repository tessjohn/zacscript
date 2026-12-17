let loading;
export function loadModule() {
  return loading ??= WebAssembly.compileStreaming(fetch('zacscript.wasm')).catch(error => {
    loading = null;
    throw error;
  });
}

export function sourceWithinLimit(doc) {
  const maxBytes = 64 * 1024;
  if (doc.length > maxBytes) return null;
  const source = doc.toString();
  return new TextEncoder().encode(source).length <= maxBytes ? source : null;
}

let worker, cancel;

// CodeMirror only applies lint results to the exact document snapshot it requested.
// Reuse the worker between checks, but don't queue work behind a stalled draft.
export async function analyze(view) {
  const { doc } = view.state;
  const source = sourceWithinLimit(doc);
  if (!source) return [];
  const module = await loadModule();
  if (view.state.doc !== doc) return [];
  cancel?.();
  worker ??= new Worker('analysis-worker.js');
  return new Promise(resolve => {
    const current = worker;
    function finish(diagnostics) {
      clearTimeout(timer);
      current.onmessage = current.onerror = cancel = null;
      // CodeMirror remaps old underlines while typing. Explain needs an exact match.
      for (const diagnostic of diagnostics) diagnostic.doc = doc;
      resolve(diagnostics);
    }
    cancel = () => {
      current.terminate();
      worker = null;
      finish([]);
    };
    const timer = setTimeout(cancel, 5000);
    current.onerror = cancel;
    current.onmessage = ({ data }) => data === null ? cancel() : finish(data);
    current.postMessage({ module, source });
  });
}
