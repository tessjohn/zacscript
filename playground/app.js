import { basicSetup, EditorView } from 'codemirror';
import { EditorState } from '@codemirror/state';
import { completeFromList, ifNotIn } from '@codemirror/autocomplete';
import { linter } from '@codemirror/lint';
import { HighlightStyle, StreamLanguage, syntaxHighlighting } from '@codemirror/language';
import { tags } from '@lezer/highlight';
import {
  createIcons, ArrowUpRight, BookOpen, Box, Braces, Copy, Cpu, FileCode, GitBranch,
  Hand, Layers, List, MessageCircleQuestion, Play, Repeat, RotateCcw, ShieldCheck, Square, Terminal, Trash2, Variable,
} from 'lucide';
import { examples } from './examples.js';
import { analyze, loadModule, sourceWithinLimit } from './analysis.js';
import { explain } from './explain.js';
import './style.css';

const $ = selector => document.querySelector(selector);
const output = $('#output');
const status = $('#status');
const keywords = 'fun return print var const if else for in while next break class this nil true false begin rescue raise assert switch case default and or retry ignore exception delegate use as defer require ensure'.split(' ');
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
const extensions = [basicSetup, language, EditorView.lineWrapping,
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

function finish(label, state = '') {
  clearTimeout(deadline);
  worker?.terminate();
  worker = null;
  $('#run').hidden = false;
  $('#stop').hidden = true;
  status.textContent = label;
  status.className = state;
}

async function run() {
  if (worker) return;
  output.textContent = '';
  const source = sourceWithinLimit(editor.state.doc);
  if (source === null) {
    return finish('Source exceeds 64 KiB.', 'error');
  }
  const checkOnly = !!selected.checkOnly;
  const action = checkOnly ? 'Checking…' : 'Running…';
  status.textContent = module ? action : 'Loading interpreter…';
  status.className = '';
  $('#run').hidden = true;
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
      else if (data.code === 0) finish(checkOnly ? 'Check complete' : 'Finished successfully', 'success');
      else finish(data.code === 65 ? 'Compile error' : 'Runtime error', 'error');
    };
    module ??= await loadModule();
    if (worker !== current) return;
    status.textContent = action;
    current.postMessage({ module, source, checkOnly });
    deadline = setTimeout(() => {
      if (worker === current) finish('Timed out after 5 seconds.', 'error');
    }, 5000);
  } catch (error) {
    if (!current || worker === current) finish(error.message, 'error');
  }
}

function select(example) {
  if (selected) selected.draft = editor.state;
  selected = example;
  editor.setState(example.draft ?? EditorState.create({ doc: example.source, extensions }));
  const index = examples.indexOf(example);
  const lessons = examples.filter(item => item.chapter === example.chapter);
  const lessonIndex = lessons.indexOf(example);
  const learning = !!example.question;
  $('main').classList.toggle('learning', learning);
  $('#chapter-info').hidden = !learning;
  $('#lesson-notes').hidden = !learning;
  $('#lesson-index').open = true;
  $('#lesson-result').open = false;
  $('#lesson-comparison').hidden = !example.comparison;
  $('#lesson-comparison').open = false;
  if (example.comparison) {
    $('#comparison-source').textContent = example.comparison.source;
    $('#comparison-output').textContent = example.comparison.expected;
  }
  $('#index-progress').textContent = `${lessonIndex + 1} / ${lessons.length}`;
  if (learning) {
    $('#question').textContent = example.question;
    $('#expected').textContent = example.expected;
    $('#lesson-explanation').textContent = example.explanation;
    $('#rationale').textContent = example.rationale;
    $('#try-it').textContent = example.tryIt;
    $('#decision').href = `https://github.com/tessjohn/zacscript/blob/main/docs/adr/0009-add-delegation.md#${example.adr}`;
  }
  history.replaceState(null, '', learning ? `#delegation/${example.id}` : location.pathname + location.search);
  $('#chapter').value = example.chapter;
  $('#progress').textContent = `Lesson ${lessonIndex + 1} of ${lessons.length}`;
  $('#lesson').textContent = example.name;
  $('#hint').textContent = example.guide;
  $('#related').hidden = !example.relatedChapter;
  if (example.relatedChapter) $('#related').textContent = `Open ${example.relatedChapter} →`;
  $('#run span').textContent = example.checkOnly ? 'Check' : 'Run';
  $('.console').classList.toggle('diagnostics', !!example.checkOnly);
  $('#previous').disabled = index === 0;
  $('#next').disabled = index === examples.length - 1;
  $('#next').textContent = examples[index + 1] && examples[index + 1].chapter !== example.chapter ? 'Next chapter →' : 'Next lesson →';
  const choices = $('#choices');
  for (const button of choices.querySelectorAll('button')) {
    const i = Number(button.dataset.index);
    button.hidden = examples[i].chapter !== example.chapter;
    button.setAttribute('aria-pressed', i === index);
  }
  const active = choices.querySelector(`[data-index="${index}"]`);
  choices.scrollLeft = active.offsetLeft - (choices.clientWidth - active.offsetWidth) / 2;
  if (learning) choices.scrollTop = active.offsetTop - choices.offsetTop - choices.clientHeight / 2 + active.offsetHeight / 2;
  output.textContent = '';
  finish('Ready');
}

let chapter;
let number;
for (const example of examples) {
  if (example.chapter && example.chapter !== chapter) {
    chapter = example.chapter;
    number = 0;
    $('#chapter').add(new Option(chapter, chapter));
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
function openChapter(name) {
  select(examples.find(example => example.chapter === name));
}
$('#chapter').onchange = event => openChapter(event.target.value);
$('#principles').onclick = () => openChapter('Principles');
$('#related').onclick = () => openChapter(selected.relatedChapter);
function openDelegationLink() {
  if (!location.hash) select(examples[0]);
  else if (location.hash === '#delegation') openChapter('Delegation');
  else {
    const example = examples.find(item => item.id && location.hash === `#delegation/${item.id}`);
    if (example) select(example);
  }
}
window.addEventListener('hashchange', openDelegationLink);
$('#previous').onclick = () => select(examples[examples.indexOf(selected) - 1]);
$('#next').onclick = () => select(examples[examples.indexOf(selected) + 1]);
createIcons({ icons: { ArrowUpRight, BookOpen, Box, Braces, Copy, Cpu, FileCode, GitBranch,
  Hand, Layers, List, MessageCircleQuestion, Play, Repeat, RotateCcw, ShieldCheck, Square, Terminal, Trash2, Variable } });
$('#explain').onclick = () => explain(editor.state);
$('#run').onclick = run;
$('#stop').onclick = () => finish('Stopped');
$('#clear').onclick = () => {
  output.textContent = '';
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
if (location.hash.startsWith('#delegation')) openDelegationLink();
if (!selected) {
  select(examples[0]);
  run();
}
