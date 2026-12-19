import { basicSetup, EditorView } from 'codemirror';
import { Decoration } from '@codemirror/view';
import { EditorState, StateEffect, StateField } from '@codemirror/state';
import { completeFromList, ifNotIn } from '@codemirror/autocomplete';
import { linter } from '@codemirror/lint';
import { HighlightStyle, StreamLanguage, syntaxHighlighting } from '@codemirror/language';
import { tags } from '@lezer/highlight';
import {
  createIcons, ArrowUpRight, BookOpen, Box, Braces, Copy, Cpu, FileCode, GitBranch,
  Hand, Layers, List, MessageCircleQuestion, Play, Repeat, RotateCcw, ShieldCheck, Square, Terminal, Trash2, Variable,
} from 'lucide';
import { examples, principles } from './examples.js';
import { analyze, loadModule, sourceWithinLimit } from './analysis.js';
import { explain } from './explain.js';
import './style.css';

const $ = selector => document.querySelector(selector);
const output = $('#output');
const status = $('#status');
const contracts = $('#contracts');
const strict = $('#strict');
const keywords = 'fun return print var const if else for in while next break class this nil true false begin rescue raise assert switch case default and or retry ignore exception delegate use as defer require ensure mut'.split(' ');
const builtins = 'filter map reduce find any all sortBy groupBy mapKeys mapValues hasField delete clock str HashMap has len push pop insert remove'.split(' ');
const keyword = new RegExp(`(?:${keywords.join('|')})\\b`);
const language = StreamLanguage.define({
  languageData: {
    autocomplete: ifNotIn(['string', 'comment'], completeFromList([
      ...keywords.map(label => ({ label, type: 'keyword' })),
      ...builtins.map(label => ({ label, type: 'function' })),
    ])),
  },
  token(stream) {
    if (stream.eatSpace()) return null;
    if (stream.match(/\/\/.*/)) return 'comment';
    if (stream.match(/"[^"]*"?/)) return 'string';
    if (stream.match(/\d+(\.\d+)?/)) return 'number';
    if (stream.match(keyword)) return 'keyword';
    if (stream.match(/\w+(?=\s*\()/)) return 'variableName.function';
    if (!stream.match(/\w+/)) stream.next();
    return null;
  },
});
// Execution diagnostics annotate only the exact snapshot that produced them.
const setDiagnosticLines = StateEffect.define();
const diagnosticLines = StateField.define({
  create: () => Decoration.none,
  update(value, transaction) {
    if (transaction.docChanged) value = Decoration.none;
    for (const effect of transaction.effects) {
      if (effect.is(setDiagnosticLines)) value = effect.value;
    }
    return value;
  },
  provide: field => EditorView.decorations.from(field),
});

function showDiagnosticLines(diagnostics, doc) {
  if (editor.state.doc !== doc) return;
  const lines = new Map();
  for (const text of diagnostics.split('\n')) {
    const warning = text.match(/^\[line (\d+)\] Warning:/);
    const error = text.match(/^\[line (\d+)\] Error\b|^\s*--> main\.zac:(\d+):\d+\s*$/);
    const number = Number(error?.[1] ?? error?.[2] ?? warning?.[1]);
    if (!Number.isInteger(number) || number < 1 || number > doc.lines) continue;
    if (error || !lines.has(number)) lines.set(number, error ? 'error' : 'warning');
  }
  const decorations = [...lines].map(([number, severity]) =>
    Decoration.line({ class: `cm-result-${severity}` }).range(doc.line(number).from));
  editor.dispatch({ effects: setDiagnosticLines.of(Decoration.set(decorations, true)) });
}

const extensions = [basicSetup, language, diagnosticLines, EditorView.lineWrapping,
  EditorView.theme({}, { dark: true }),
  linter(analyze, { delay: 250 }),
  EditorView.contentAttributes.of({ 'aria-label': 'Zacscript editor' }),
  syntaxHighlighting(HighlightStyle.define([
    { tag: tags.keyword, color: '#d0a0ff' },
    { tag: tags.function(tags.variableName), color: '#77d5ff' },
    { tag: tags.string, color: '#90e9ba' },
    { tag: tags.number, color: '#ffb97d' },
    { tag: tags.comment, color: '#96a5bc', fontStyle: 'italic' },
  ])),
];
const editor = new EditorView({ parent: $('#code') });
let selected;
let worker;
let module;
let deadline;
let comparisonWorker;
let comparisonDeadline;
let comparisonURL;

function finishComparison() {
  clearTimeout(comparisonDeadline);
  comparisonWorker?.terminate();
  comparisonWorker = null;
  if (comparisonURL) URL.revokeObjectURL(comparisonURL);
  comparisonURL = null;
  $('#run-comparison').disabled = false;
  $('#run-comparison').textContent = 'Run JavaScript';
}

function runComparison() {
  if (comparisonWorker) return;
  const result = $('#comparison-output');
  result.textContent = '';
  $('#run-comparison').disabled = true;
  $('#run-comparison').textContent = 'Running JavaScript…';
  try {
    // Only the bundled, read-only comparison runs here, never the editor draft.
    comparisonURL = URL.createObjectURL(new Blob([
      'console.log = (...values) => postMessage({ text: values.map(String).join(" ") + "\\n" });\n',
      selected.comparison.source,
      '\npostMessage({ done: true });',
    ], { type: 'text/javascript' }));
    const current = comparisonWorker = new Worker(comparisonURL);
    current.onmessage = ({ data }) => {
      if (comparisonWorker !== current) return;
      if (data.done) finishComparison();
      else result.append(data.text);
    };
    current.onerror = event => {
      if (comparisonWorker !== current) return;
      result.append(event.message || 'Could not run JavaScript.');
      finishComparison();
    };
    comparisonDeadline = setTimeout(() => {
      result.append('JavaScript timed out after 5 seconds.');
      finishComparison();
    }, 5000);
  } catch (error) {
    result.textContent = error.message;
    finishComparison();
  }
}

function finish(label, state = '') {
  clearTimeout(deadline);
  worker?.terminate();
  worker = null;
  $('#run').hidden = false;
  $('#effects').disabled = false;
  $('#check').disabled = false;
  $('#check-lint').disabled = false;
  $('#stop').hidden = true;
  status.textContent = label;
  status.className = state;
}

async function run(mode = 'run') {
  if (worker) return;
  output.textContent = '';
  const doc = editor.state.doc;
  editor.dispatch({ effects: setDiagnosticLines.of(Decoration.none) });
  const source = sourceWithinLimit(doc);
  if (source === null) {
    return finish('Source exceeds 64 KiB.', 'error');
  }
  const effectsOnly = mode === 'effects';
  const checkOnly = mode === 'check' || mode === 'lint';
  const lintEnabled = mode === 'lint';
  const testOnly = mode === 'run' && !!selected.testOnly;
  const contractsEnabled = contracts.checked;
  const strictEnabled = !testOnly && strict.checked;
  const action = effectsOnly ? 'Analyzing effects…' : checkOnly ? 'Checking…' : testOnly ? 'Testing…' : 'Running…';
  status.textContent = module ? action : 'Loading interpreter…';
  status.className = '';
  $('#run').hidden = true;
  $('#effects').disabled = true;
  $('#check').disabled = true;
  $('#check-lint').disabled = true;
  $('#stop').hidden = false;
  let current;
  try {
    current = new Worker('worker.js');
    worker = current;
    current.onerror = event => {
      if (worker === current) finish(event.message || 'Could not start interpreter', 'error');
    };
    current.onmessage = ({ data }) => {
      if (worker !== current) return;
      if (data.text) output.append(data.text);
      else if (data.error) finish(data.error, 'error');
      else if (typeof data.code === 'number') {
        showDiagnosticLines(data.diagnostics ?? '', doc);
        if (data.code === 0) {
          const warnings = checkOnly && /^\[line \d+\] Warning:/m.test(data.diagnostics ?? '');
          finish(effectsOnly ? 'Effects analyzed (not executed)' : warnings ? 'Checked with warnings (not executed)' : checkOnly ? 'Checked successfully (not executed)' : testOnly ? 'Tests passed' : 'Finished successfully', warnings ? 'warning' : 'success');
        } else if (testOnly && data.code === 1) finish('Tests failed', 'error');
        else finish(data.code === 65 ? 'Compile error' : 'Runtime error', 'error');
      }
    };
    module ??= await loadModule();
    if (worker !== current) return;
    status.textContent = action;
    current.postMessage({ module, source, testOnly, contractsEnabled, effectsOnly, strictEnabled, checkOnly, lintEnabled });
    deadline = setTimeout(() => {
      if (worker === current) finish('Timed out after 5 seconds.', 'error');
    }, 5000);
  } catch (error) {
    if (!current || worker === current) finish(error.message, 'error');
  }
}

function select(example) {
  finishComparison();
  if (selected) selected.draft = editor.state;
  selected = example;
  editor.setState(example.draft ?? EditorState.create({ doc: example.source, extensions }));
  editor.dispatch({ effects: setDiagnosticLines.of(Decoration.none) });
  const index = examples.indexOf(example);
  const lessons = examples.filter(item => item.chapter === example.chapter);
  const lessonIndex = lessons.indexOf(example);
  const learning = !!example.question;
  const chapterMeta = principles.find(item => item.chapter === example.chapter);
  const freePlay = example.chapter === 'Playground';
  $('main').classList.toggle('learning', learning);
  $('main').classList.toggle('free-play', freePlay);
  $('#chapter-info').hidden = !learning;
  $('#lesson-notes').hidden = !learning;
  $('#lesson-index').hidden = freePlay;
  $('#guide .steps').hidden = freePlay;
  $('#progress').hidden = freePlay;
  $('#lesson-index').open = true;
  $('#lesson-result').open = false;
  $('#python-comparison').hidden = !example.pythonComparison;
  $('#python-comparison').open = false;
  $('#python-source').textContent = example.pythonComparison ?? '';
  $('#lesson-comparison').hidden = !example.comparison;
  $('#lesson-comparison').open = false;
  if (example.comparison) {
    $('#comparison-source').textContent = example.comparison.source;
    $('#comparison-output').textContent = 'Not run yet.';
  }
  $('#index-progress').textContent = `${lessonIndex + 1} / ${lessons.length}`;
  if (learning) {
    $('#chapter-info .eyebrow').textContent = `Principles / ${example.chapter} · ${lessons.length} short lessons`;
    $('#chapter-info h2').textContent = chapterMeta.heading;
    $('#question').textContent = example.question;
    $('#expected').textContent = example.expected;
    $('#lesson-explanation').textContent = example.explanation;
    $('#rationale').textContent = example.rationale;
    $('#try-it').textContent = example.tryIt;
    $('#decision').href = `https://github.com/tessjohn/zacscript/blob/main/docs/adr/${example.chapter === 'Delegation' ? `0009-add-delegation.md#${example.adr}` : example.adr}`;
  }
  history.replaceState(null, '', freePlay ? '#playground' : learning ? `#${chapterMeta.slug}/${example.id}` : location.pathname + location.search);
  $('#progress').textContent = `Lesson ${lessonIndex + 1} of ${lessons.length}`;
  $('#lesson').textContent = example.name;
  $('#hint').textContent = example.guide;
  $('#contract-settings').hidden = !example.contractControls;
  $('#mutation-settings').hidden = !example.mutationControls && !freePlay;
  $('#diagnostic-settings').hidden = !example.diagnosticControls && !freePlay;
  strict.checked = false;
  contracts.checked = true;
  $('#contract-state').textContent = 'On';
  $('#run span').textContent = example.testOnly ? 'Test' : 'Run';
  const choices = $('#choices');
  const principle = principles.find(item => item.chapter ? item.chapter === example.chapter : item.name === example.name);
  const inPrinciples = !!principle;
  $('#chapter').value = freePlay ? 'Playground' : inPrinciples ? 'Principles' : 'Tutorials';
  $('#principle-heading').textContent = inPrinciples ? 'Key language decisions' : 'Language basics';
  for (const group of choices.querySelectorAll('.principle-group')) {
    group.hidden = group.dataset.section !== $('#chapter').value;
    group.open = inPrinciples ? group.dataset.principle === principle.name : group.dataset.chapter === example.chapter;
  }
  for (const button of choices.querySelectorAll('button')) {
    const i = Number(button.dataset.index);
    const isPrinciple = examples[i].chapter === 'Principles' || principles.some(item => item.chapter === examples[i].chapter);
    button.hidden = freePlay ? examples[i] !== example : examples[i].chapter === 'Playground' || isPrinciple !== inPrinciples;
    button.setAttribute('aria-pressed', i === index);
  }
  const sequence = [...choices.querySelectorAll('button')].filter(button => !button.hidden).map(button => examples[Number(button.dataset.index)]);
  const position = sequence.indexOf(example);
  $('#previous').disabled = position === 0;
  $('#next').disabled = position === sequence.length - 1;
  $('#previous').onclick = () => select(sequence[position - 1]);
  $('#next').onclick = () => select(sequence[position + 1]);
  $('#next').textContent = sequence[position + 1] && sequence[position + 1].chapter !== example.chapter ? 'Next chapter →' : 'Next lesson →';
  const active = choices.querySelector(`[data-index="${index}"]`);
  choices.scrollLeft = active.offsetLeft - (choices.clientWidth - active.offsetWidth) / 2;
  choices.scrollTop += active.getBoundingClientRect().top - choices.getBoundingClientRect().top - (choices.clientHeight - active.offsetHeight) / 2;
  output.textContent = '';
  finish('Ready');
}

let chapter;
let number;
for (const example of examples) {
  if (example.chapter && example.chapter !== chapter) {
    chapter = example.chapter;
    number = 0;
  } else {
    example.chapter = chapter;
  }
  const button = document.createElement('button');
  number++;
  button.innerHTML = example.question ? `<span class="lesson-number">${String(number).padStart(2, '0')}</span>${example.name}`
    : `<i data-lucide="${example.icon}"></i>${example.name}`;
  button.onclick = () => select(example);
  button.dataset.index = examples.indexOf(example);
  $('#choices').append(button);
}
for (const principle of principles) {
  if (!principle.chapter) {
    $('#choices').append($(`#choices [data-index="${examples.findIndex(example => example.name === principle.name)}"]`));
    continue;
  }
  const group = document.createElement('details');
  group.className = 'principle-group';
  group.dataset.principle = principle.name;
  group.dataset.section = 'Principles';
  const summary = document.createElement('summary');
  summary.textContent = principle.name;
  group.append(summary);
  for (const example of examples.filter(item => item.chapter === principle.chapter)) {
    group.append($(`#choices [data-index="${examples.indexOf(example)}"]`));
  }
  $('#choices').append(group);
}
for (const name of new Set(examples.map(example => example.chapter))) {
  if (name === 'Principles' || name === 'Playground' || principles.some(principle => principle.chapter === name)) continue;
  const group = document.createElement('details');
  group.className = 'principle-group';
  group.dataset.chapter = name;
  group.dataset.section = 'Tutorials';
  const summary = document.createElement('summary');
  summary.textContent = name;
  group.append(summary);
  for (const example of examples.filter(item => item.chapter === name)) {
    group.append($(`#choices [data-index="${examples.indexOf(example)}"]`));
  }
  $('#choices').append(group);
}
function openChapter(name) {
  select(examples.find(example => example.chapter === (name === 'Principles' ? 'Delegation' : name === 'Tutorials' ? 'Getting started' : name)));
}
$('#chapter').onchange = event => openChapter(event.target.value);
$('#principles').onclick = () => openChapter('Principles');
function openLessonLink() {
  if (!location.hash) openChapter('Principles');
  else if (location.hash === '#playground') openChapter('Playground');
  else {
    const [slug, id] = location.hash.slice(1).split('/');
    const chapterMeta = principles.find(item => item.slug === slug);
    if (!chapterMeta) return;
    if (!id) openChapter(chapterMeta.chapter);
    else {
      const example = examples.find(item => item.chapter === chapterMeta.chapter && item.id === id);
      if (example) select(example);
    }
  }
}
window.addEventListener('hashchange', openLessonLink);
createIcons({ icons: { ArrowUpRight, BookOpen, Box, Braces, Copy, Cpu, FileCode, GitBranch,
  Hand, Layers, List, MessageCircleQuestion, Play, Repeat, RotateCcw, ShieldCheck, Square, Terminal, Trash2, Variable } });
$('#explain').onclick = () => explain(editor.state);
$('#run').onclick = () => run();
$('#effects').onclick = () => run('effects');
$('#check').onclick = () => run('check');
$('#check-lint').onclick = () => run('lint');
strict.onchange = () => { output.textContent = ''; editor.dispatch({ effects: setDiagnosticLines.of(Decoration.none) }); finish('Ready'); };
$('#run-comparison').onclick = runComparison;
contracts.onchange = () => {
  $('#contract-state').textContent = contracts.checked ? 'On' : 'Off';
  output.textContent = '';
  finish('Ready');
};
$('#stop').onclick = () => finish('Stopped');
$('#clear').onclick = () => {
  output.textContent = '';
  editor.dispatch({ effects: setDiagnosticLines.of(Decoration.none) });
  if (!worker) finish('Ready');
};
$('#reset').onclick = () => {
  editor.dispatch({ changes: { from: 0, to: editor.state.doc.length, insert: selected.source } });
  select(selected);
};
$('#copy').onclick = async () => {
  try {
    await navigator.clipboard.writeText(editor.state.doc.toString());
    if (!worker) finish('Code copied');
  } catch {
    if (!worker) finish('Clipboard access denied', 'error');
  }
};
if (/Mac|iPhone|iPad/.test(navigator.platform)) $('kbd').textContent = '⌘ ↵';
document.addEventListener('keydown', event => {
  if (!$('#explanation').open && (event.ctrlKey || event.metaKey) && event.key === 'Enter') {
    event.preventDefault();
    event.stopPropagation();
    run();
  }
}, true);
if (location.hash) openLessonLink();
if (!selected) {
  openChapter('Principles');
  run();
}
