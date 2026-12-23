// The guest page of a gateway: read a thread, write in it, deposit a document, nothing else.
// The code arrives in the link fragment (#agp-…), never sent to the server before the
// "Enter" click, so a link preview does not consume it. The guest token returned by
// activation is kept in this browser (localStorage); long polling keeps the thread up to
// date.

import { effectiveLanguage, readLanguage, setAppLanguage, tp } from '/static/js/i18n/i18n-pure.js';
import { forgetToken, storeToken, takeToken } from './guest-token-pure.js';

const API = '/api/v3/gateway';
const HEADER = 'X-Odea-Gateway';
const $ = (id) => document.getElementById(id);

let token = read();
let latest = 0;
let inWaiting = false;

// A token kept by the page before its rename is moved to the current key here (#1721).
function read() { try { return takeToken(localStorage); } catch (e) { return ''; } }
function keep(j) { try { if (j) storeToken(localStorage, j); else forgetToken(localStorage); } catch (e) { /* nothing */ } }

class Refusal extends Error {
  constructor(status, body) { super((body && body.why) || `Erreur ${status}`); this.status = status; this.corps = body; }
}

async function call(methodName, filePath, body) {
  const headers = {};
  if (token) headers[HEADER] = token;
  if (body !== undefined) headers['Content-Type'] = 'application/json';
  const r = await fetch(API + filePath, { method: methodName, headers, cache: 'no-store',
    body: body === undefined ? undefined : JSON.stringify(body) });
  let data = null;
  try { data = await r.json(); } catch (e) { data = null; }
  if (!r.ok) throw new Refusal(r.status, data);
  return data;
}

function el(tag, attrs, ...children) {
  const n = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (k === 'text') n.textContent = v;
    else if (k === 'class') n.className = v;
    else if (k.startsWith('on')) n.addEventListener(k.slice(2), v);
    else n.setAttribute(k, v);
  }
  for (const e of children) if (e != null) n.append(e);
  return n;
}

// A minimal and safe Markdown: **bold**, *italic*, `code`. Plain text only (textContent),
// never HTML coming from the thread.
function online(text) {
  const frag = document.createDocumentFragment();
  const re = /(\*\*[^*\n]+\*\*|`[^`\n]+`|\*[^*\n]+\*)/g;
  let i = 0;
  for (const m of text.matchAll(re)) {
    if (m.index > i) frag.append(text.slice(i, m.index));
    const t = m[0];
    if (t.startsWith('**')) frag.append(el('strong', { text: t.slice(2, -2) }));
    else if (t.startsWith('`')) frag.append(el('code', { text: t.slice(1, -1) }));
    else frag.append(el('em', { text: t.slice(1, -1) }));
    i = m.index + t.length;
  }
  if (i < text.length) frag.append(text.slice(i));
  return frag;
}

let language = 'fr';
let fmt = new Intl.DateTimeFormat('fr-FR', { dateStyle: 'short', timeStyle: 'short' });

// The guest's language: their own choice, otherwise that of the instance and of their
// browser, the same rule as the interface.
async function chooseLanguage() {
  let server = null;
  try { server = (await (await fetch('/api/v3/ui/session', { cache: 'no-store' })).json()).lang; } catch (e) { /* the browser decides */ }
  let storage = null;
  try { storage = window.localStorage; } catch (e) { /* refused */ }
  language = effectiveLanguage(readLanguage(storage), navigator.language, server);
  setAppLanguage(language);
  fmt = new Intl.DateTimeFormat(language === 'fr' ? 'fr-FR' : 'en-GB', { dateStyle: 'short', timeStyle: 'short' });
  document.documentElement.lang = language;
  for (const n of document.querySelectorAll('[data-i18n]')) n.textContent = tp(n.dataset.i18n);
  for (const n of document.querySelectorAll('[data-i18n-ph]')) n.placeholder = tp(n.dataset.i18nPh);
  for (const n of document.querySelectorAll('[data-i18n-aria]')) n.setAttribute('aria-label', tp(n.dataset.i18nAria));
  for (const n of document.querySelectorAll('[data-i18n-title]')) n.title = tp(n.dataset.i18nTitle);
}

/**
 * A line about the life of MY access, said in my language; in French, the server's text.
 */
function systemText(m) {
  const a = m.access;
  if (!a || language === 'fr') return null;
  if (!['code', 'entry', 'soon', 'extended'].includes(a.step)) return null;
  return tp(`guest.line_${a.step}`, { par: a.by || '', dans: a.in || '', quand: a.up_to || a.expires_on || '' });
}

const whenAt = (iso) => { try { return fmt.format(new Date(iso)); } catch (e) { return iso || ''; } };

function show(section) {
  for (const id of ['guest-entry', 'guest-closed', 'guest-thread']) $(id).hidden = id !== section;
  $('guest-compose').hidden = section !== 'guest-thread';
}

function closed() {
  token = ''; keep('');
  // An old access has ended, but there is a new code in the link: one can enter.
  show(linkCode() ? 'guest-entry' : 'guest-closed');
  $('guest-deposit').hidden = true;
}

function setHeader(f) {
  delete $('guest-subject').dataset.i18n;
  $('guest-subject').textContent = f.subject || tp('guest.thread', { n: f.thread });
  $('guest-who').textContent = tp('guest.you', { nom: f.name, quand: whenAt(f.expires_on) })
    + (f.closed ? tp('guest.read_only') : '');
  $('guest-help-agent').textContent = f.help || '';
  document.title = tp('guest.window_title', { sujet: f.subject || tp('guest.thread', { n: f.thread }) });
  $('guest-text').disabled = $('guest-send').disabled = $('guest-open-deposit').disabled = !!f.closed;
}

function messageEl(m) {
  const cls = ['guest-message', m.type === 'system' ? 'system' : '', m.mine ? 'mine' : ''].join(' ').trim();
  return el('li', { class: cls, id: `m${m.id}` },
    el('div', { class: 'guest-message-head' },
      el('b', { text: m.author }),
      m.kind === 'guest' ? el('span', { class: 'guest-tag', text: tp('msg.guest') }) : null,
      el('span', { text: whenAt(m.at) })),
    el('div', { class: 'guest-message-body' }, m.content == null ? tp('guest.erased') : online(systemText(m) || m.content)),
    m.document ? el('button', { class: 'guest-link', type: 'button', text: tp('guest.doc_ref', { titre: m.document.title || m.document.id }),
      onclick: () => openDoc(m.document.id) }) : null,
    m.attachment ? el('div', { class: 'guest-muted', text: tp('guest.attachment', { nom: m.attachment.name }) }) : null);
}

function setThread(f) {
  setHeader(f);
  const list = $('guest-messages');
  if (f.older && !document.getElementById('guest-older')) {
    list.prepend(el('li', { id: 'guest-older', class: 'guest-muted', text: tp('guest.older') }));
  }
  const inBottom = window.innerHeight + window.scrollY >= document.body.scrollHeight - 80;
  for (const m of f.messages || []) {
    if (document.getElementById(`m${m.id}`)) continue;
    list.append(messageEl(m));
    latest = Math.max(latest, m.id);
  }
  // Lines the guest does not read still move forward.
  latest = Math.max(latest, f.last || 0);
  const docList = f.documents || [];
  delete $('guest-docs-title').dataset.i18n;
  $('guest-docs-title').textContent = tp('guest.documents_n', { n: f.documents_total ?? docList.length });
  $('guest-docs-list').replaceChildren(...docList.map((d) => el('li', null,
    el('button', { class: 'guest-link', type: 'button', text: d.title, onclick: () => openDoc(d.id) }),
    el('span', { class: 'guest-muted', text: ` — ${d.author || ''}, ${whenAt(d.at)}` }))));
  if (inBottom && (f.messages || []).length) window.scrollTo(0, document.body.scrollHeight);
  return f.more_remaining;
}

async function openDoc(id) {
  try {
    const d = await call('GET', `/documents/${id}`);
    $('guest-docs').open = true;
    $('guest-doc-title').textContent = d.title;
    $('guest-doc-content').textContent = d.content;
    $('guest-doc').hidden = false;
    $('guest-doc').scrollIntoView({ block: 'start' });
  } catch (e) { if (e.status === 401) closed(); }
}

async function load() {
  let remainder = true;
  while (remainder) remainder = setThread(await call('GET', `/thread?after=${latest}`));
}

async function loop() {
  if (inWaiting) return;
  inWaiting = true;
  while (token) {
    try {
      const f = await call('GET', `/wait?after=${latest}`);
      if (setThread(f)) await load();
      $('guest-status').textContent = '';
    } catch (e) {
      if (e.status === 401) { closed(); break; }
      $('guest-status').textContent = tp('guest.lost');
      await new Promise((r) => setTimeout(r, 5000));
    }
  }
  inWaiting = false;
}

async function startUp() {
  show('guest-thread');
  try {
    await load();
    window.scrollTo(0, document.body.scrollHeight);
  } catch (e) {
    if (e.status === 401) { closed(); return; }
    $('guest-status').textContent = (e.corps && e.corps.why) || tp('guest.no_answer');
  }
  loop();
}

function linkCode() {
  const c = decodeURIComponent((location.hash || '').slice(1)).trim();
  return c.startsWith('agp-') ? c : '';
}

$('guest-enter').addEventListener('click', async () => {
  const code = linkCode();
  const b = $('guest-enter');
  b.disabled = true;
  try {
    const r = await call('POST', '/activate', { code });
    token = r.token; keep(token);
    history.replaceState(null, '', location.pathname);  // the code has been used: out of the address
    setThread(r);
    await startUp();
  } catch (e) {
    if (e.status === 401) { history.replaceState(null, '', location.pathname); closed(); }
    else $('guest-entry-error').textContent = (e.corps && e.corps.why) || tp('guest.no_answer');
  } finally { b.disabled = false; }
});

$('guest-compose').addEventListener('submit', async (ev) => {
  ev.preventDefault();
  const text = $('guest-text').value.trim();
  if (!text) return;
  $('guest-send').disabled = true;
  try {
    await call('POST', '/messages', { content: text });
    $('guest-text').value = '';
    $('guest-compose-error').textContent = '';
    setThread(await call('GET', `/thread?after=${latest}`));
    window.scrollTo(0, document.body.scrollHeight);
  } catch (e) {
    if (e.status === 401) closed();
    else $('guest-compose-error').textContent = (e.corps && e.corps.why) || tp('guest.send_failed');
  } finally { $('guest-send').disabled = false; }
});

$('guest-text').addEventListener('keydown', (ev) => {
  if (ev.key === 'Enter' && (ev.ctrlKey || ev.metaKey)) { ev.preventDefault(); $('guest-compose').requestSubmit(); }
});

$('guest-open-deposit').addEventListener('click', () => {
  $('guest-deposit').hidden = false;
  $('guest-deposit-title').focus();
  $('guest-deposit').scrollIntoView({ block: 'start' });
});
$('guest-deposit-cancel').addEventListener('click', () => { $('guest-deposit').hidden = true; });
$('guest-doc-close').addEventListener('click', () => { $('guest-doc').hidden = true; });
$('guest-deposit-file').addEventListener('change', async (ev) => {
  const f = ev.target.files && ev.target.files[0];
  if (!f) return;
  $('guest-deposit-content').value = await f.text();
  if (!$('guest-deposit-title').value) $('guest-deposit-title').value = f.name.replace(/\.[^.]+$/, '');
});
$('guest-deposit').addEventListener('submit', async (ev) => {
  ev.preventDefault();
  try {
    await call('POST', '/documents', { title: $('guest-deposit-title').value, content: $('guest-deposit-content').value });
    $('guest-deposit').reset();
    $('guest-deposit').hidden = true;
    $('guest-deposit-error').textContent = '';
    setThread(await call('GET', `/thread?after=${latest}`));
  } catch (e) {
    if (e.status === 401) closed();
    else $('guest-deposit-error').textContent = (e.corps && e.corps.why) || tp('guest.deposit_failed');
  }
});

chooseLanguage().then(() => {
  if (token) startUp();
  else if (linkCode()) show('guest-entry');
  else closed();
});
