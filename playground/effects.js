import { loadModule, sourceWithinLimit } from './analysis.js';

const dialog = document.querySelector('#effects-dialog');
const scope = dialog.querySelector('#effects-scope');
const output = dialog.querySelector('#effects-report');
let request;

function stop() {
  if (!request) return;
  clearTimeout(request.timer);
  request.worker?.terminate();
  request = null;
}

function close() {
  stop();
  scope.onchange = null;
  output.textContent = '';
  dialog.close();
}

dialog.querySelector('#effects-close').onclick = close;
dialog.oncancel = event => { event.preventDefault(); close(); };

function location({ line, column }) {
  return `${line}:${column}`;
}

export function formatEffects(entries) {
  if (!entries.length) return 'No calls or functions in this scope.';
  return entries.map(entry => {
    const effects = entry.effects.map(effect => {
      const description = effect.kind === 'unknown'
        ? `Unknown effects: ${effect.reason}`
        : `${effect.certainty === 'established' ? 'Mutation' : 'May modify'} ${effect.target}${effect.path ?? ''}`;
      return `  ${description} (origin ${location(effect.origin)})`;
    });
    return [`${location(entry.location)}  ${entry.expression}`, ...(effects.length ? effects : ['  No mutation detected.'])].join('\n');
  }).join('\n\n');
}

export async function explainEffects(state) {
  stop();
  scope.disabled = true;
  scope.value = 'all';
  scope.onchange = null;
  const source = sourceWithinLimit(state.doc);
  const { from, to } = state.selection.main;
  const startLine = state.doc.lineAt(from).number;
  const endLine = state.doc.lineAt(to > from ? to - 1 : to).number;
  dialog.showModal();
  if (source === null) {
    output.textContent = 'Source exceeds 64 KiB.';
    return;
  }
  output.textContent = 'Analyzing draft…';
  const current = request = {};
  const finish = message => {
    if (request !== current) return;
    stop();
    output.textContent = message;
  };
  try {
    const module = await loadModule();
    if (request !== current) return;
    const worker = current.worker = new Worker('analysis-worker.js');
    current.timer = setTimeout(() => finish('Effects analysis timed out after 5 seconds.'), 5000);
    worker.onerror = () => finish('Could not complete effects analysis.');
    worker.onmessage = ({ data }) => {
      if (request !== current) return;
      if (!data?.report) return finish(data?.error || 'Could not complete effects analysis.');
      try {
        const report = JSON.parse(data.report);
        if (report.schemaVersion !== 1 || !Array.isArray(report.entries)) throw new Error('Unsupported report');
        stop();
        scope.disabled = false;
        scope.onchange = () => {
          const entries = scope.value === 'line'
            ? report.entries.filter(entry => entry.location.line >= startLine && entry.location.line <= endLine)
            : report.entries;
          output.textContent = formatEffects(entries);
        };
        scope.onchange();
      } catch {
        // The report is untrusted text from the compiler, never markup.
        stop();
        output.textContent = 'Could not read effects report.';
      }
    };
    worker.postMessage({ module, source, mode: 'effects' });
  } catch {
    finish('Could not start effects analysis.');
  }
}
