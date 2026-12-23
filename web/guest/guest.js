// The guest page of a gateway: read a thread, write in it, deposit a document, ask a question,
// as far as the guest's rights allow and never further (#1741). The code arrives in the link
// fragment (#agp-…), never sent to the server before the "Enter" click, so a link preview does
// not consume it. The guest token returned by activation is kept in this browser (localStorage);
// long polling keeps the thread up to date while the rights allow reading it.

import { effectiveLanguage, readLanguage, setAppLanguage, tp } from '/static/js/i18n/i18n-pure.js';
import { forgetToken, storeToken, takeToken } from './guest-token-pure.js';
import { callAllowed, guestPageView } from './guest-page-pure.js';

const API = '/api/v3/gateway';
const HEADER = 'X-Odea-Gateway';
const $ = (id) => document.getElementById(id);

let token = read();
let latest = 0;
let inWaiting = false;
let redrawing = false;
let section = '';
// What the server last said about the rights. `closed` stays undefined until an answer says it.
let rights = { permissions: '', allowed: null, closed: undefined };
let view = guestPageView(rights);
let head = { subject: '', thread: 0, help: '' };
let who = { name: '', expires_on: '' };

// A token kept by the page before its rename is moved to the current key here (#1721).
function read() { try { return takeToken(localStorage); } catch (e) { return ''; } }
function keep(j) { try { if (j) storeToken(localStorage, j); else forgetToken(localStorage); } catch (e) { /* nothing */ } }

class Refusal extends Error {
  constructor(status, body) { super((body && body.why) || `Erreur ${status}`); this.status = status; this.corps = body; }
}

// A call the rights do not open is not sent at all (#1741): the page would only be refused.
async function call(methodName, filePath, body) {
  if (!callAllowed(view.calls, methodName, filePath)) {
    throw new Refusal(0, { error: 'not_allowed', why: tp('guest.not_allowed') });
  }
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

function show(next) {
  section = next;
  for (const id of ['guest-entry', 'guest-closed', 'guest-thread']) $(id).hidden = id !== next;
  applyView();
}

function closed() {
  token = ''; keep('');
  setRights({ permissions: '', allowed: null, closed: undefined });
  // An old access has ended, but there is a new code in the link: one can enter.
  show(linkCode() ? 'guest-entry' : 'guest-closed');
}

/** Sets the rights the page knows, and draws what they allow. */
function setRights(patch) {
  rights = { ...rights, ...patch };
  view = guestPageView(rights);
  applyView();
}

/** The rights of the thread answers: `allowed` and `closed` come with them. */
function absorb(f) {
  setRights({
    permissions: f.permissions || rights.permissions,
    allowed: Array.isArray(f.allowed) ? f.allowed : rights.allowed,
    closed: typeof f.closed === 'boolean' ? f.closed : rights.closed,
  });
}

/**
 * The rights of /gateway/me: the mode and the thread number, not `allowed` nor `closed`. A
 * capability list is kept only while the mode is the same; otherwise the matrix of the mode
 * applies, or one sentence for a mode the page does not know.
 */
function absorbMe(me) {
  const sameMode = me.permissions === rights.permissions;
  setRights({ permissions: me.permissions || '', allowed: sameMode ? rights.allowed : null });
  setHeader({ thread_id: me.thread_id });
  setWho(me);
}

/** The writing controls and the parts of the thread that the rights allow. */
function applyView() {
  const thread = section === 'guest-thread';
  if (!thread || !view.deposit) $('guest-deposit').hidden = true;
  if (!thread || !view.ask) $('guest-question').hidden = true;
  // The writing bar is fixed at the foot of the screen: it steps aside while a form is open, so
  // it never covers that form's buttons. The text typed stays in place.
  const formOpen = !$('guest-deposit').hidden || !$('guest-question').hidden;
  $('guest-compose').hidden = !thread || formOpen || !(view.write || view.deposit || view.ask);
  $('guest-text').hidden = $('guest-send').hidden = !view.write;
  $('guest-text').disabled = $('guest-send').disabled = !view.writeEnabled;
  $('guest-open-deposit').hidden = !view.deposit;
  $('guest-open-deposit').disabled = !view.depositEnabled;
  $('guest-open-question').hidden = !view.ask;
  $('guest-open-question').disabled = !view.askEnabled;
  $('guest-messages').hidden = $('guest-docs').hidden = !view.read;
  $('guest-notice').hidden = !view.notice;
  $('guest-notice').textContent = view.notice ? tp(view.notice) : '';
  $('guest-can').replaceChildren(...view.helpKeys.map((k) => el('li', { text: tp(k) })));
  renderWho();
}

function setHeader(f) {
  const thread = f.thread ?? f.thread_id;
  head = {
    subject: f.subject || head.subject,
    thread: thread ?? head.thread,
    help: typeof f.help === 'string' ? f.help : head.help,
  };
  const title = head.subject || tp('guest.thread', { n: head.thread });
  delete $('guest-subject').dataset.i18n;
  $('guest-subject').textContent = title;
  $('guest-help-agent').textContent = head.help;
  document.title = tp('guest.window_title', { sujet: title });
}

function setWho(f) {
  who = { name: f.name ?? who.name, expires_on: f.expires_on ?? who.expires_on };
  renderWho();
}

function renderWho() {
  $('guest-who').textContent = tp('guest.you', { nom: who.name, quand: whenAt(who.expires_on) })
    + (view.closed ? tp('guest.read_only') : '');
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
  absorb(f);
  setHeader(f);
  setWho(f);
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

const denied = (e) => e.status === 403 && !!e.corps && e.corps.error === 'gateway_permission_denied';
const reasonOf = (e) => (e.corps && e.corps.why) || tp('guest.no_answer');

/**
 * A refusal of the rights: /gateway/me is read once and the page redraws once. Answers 'changed'
 * when the calls the page may make changed, 'same' when they did not, and 'failed' when /me
 * could not be read (a failure is not an unchanged access: the caller pauses and retries).
 * @returns {Promise<'changed' | 'same' | 'failed'>}
 */
async function reconcile() {
  if (redrawing) return 'same';
  redrawing = true;
  try {
    const before = view.calls.join('|');
    absorbMe(await call('GET', '/me'));
    return view.calls.join('|') !== before ? 'changed' : 'same';
  } catch (e) {
    if (e.status === 401) closed();
    return 'failed';
  } finally { redrawing = false; }
}

/** Pause before a retry of a call that failed for a reason other than the link. */
const pause = () => new Promise((r) => setTimeout(r, 5000));

/**
 * After a refusal of the rights that changed them: the thread is read or the loop started, as
 * the new rights allow. Unchanged rights, or rights not read, draw nothing more.
 */
async function redraw() {
  if ((await reconcile()) !== 'changed') return;
  try {
    if (view.read) await load();
  } catch (e) {
    if (e.status === 401) { closed(); return; }
    $('guest-status').textContent = reasonOf(e);
  }
  loop();
}

/** A failed action: the reason is shown, and the rights are re-read when the server refused them. */
function actionFailed(e, errorId, fallbackKey) {
  if (e.status === 401) { closed(); return; }
  if (e.corps && e.corps.error === 'thread_closed') setRights({ closed: true });
  if (denied(e)) redraw();
  $(errorId).textContent = (e.corps && e.corps.why) || tp(fallbackKey);
}

async function loop() {
  if (inWaiting) return;
  inWaiting = true;
  while (token && view.wait) {
    try {
      const f = await call('GET', `/wait?after=${latest}`);
      if (setThread(f)) await load();
      $('guest-status').textContent = '';
    } catch (e) {
      if (e.status === 401) { closed(); break; }
      if (denied(e)) {
        // One re-read, one redraw: the loop stops when the same access still refuses the wait.
        const r = await reconcile();
        if (!token) break;
        if (r === 'same') { $('guest-status').textContent = reasonOf(e); break; }
        if (r === 'changed') continue;
      }
      $('guest-status').textContent = tp('guest.lost');
      await pause();
    }
  }
  inWaiting = false;
}

async function startUp() {
  show('guest-thread');
  // The rights come first. While /gateway/me cannot be read, the page says the connection is
  // lost and tries again: the link is not in question.
  while (token) {
    try {
      absorbMe(await call('GET', '/me'));
      break;
    } catch (e) {
      if (e.status === 401) { closed(); return; }
      $('guest-status').textContent = tp('guest.lost');
      await pause();
    }
  }
  if (!token) return;
  try {
    $('guest-status').textContent = '';
    if (view.read) await load();
    window.scrollTo(0, document.body.scrollHeight);
  } catch (e) {
    if (e.status === 401) { closed(); return; }
    $('guest-status').textContent = reasonOf(e);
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
    else $('guest-entry-error').textContent = reasonOf(e);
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
    if (view.read) {
      setThread(await call('GET', `/thread?after=${latest}`));
      window.scrollTo(0, document.body.scrollHeight);
    }
  } catch (e) {
    actionFailed(e, 'guest-compose-error', 'guest.send_failed');
  } finally { $('guest-send').disabled = !view.writeEnabled; }
});

$('guest-text').addEventListener('keydown', (ev) => {
  if (ev.key === 'Enter' && (ev.ctrlKey || ev.metaKey)) { ev.preventDefault(); $('guest-compose').requestSubmit(); }
});

$('guest-open-deposit').addEventListener('click', () => {
  $('guest-deposit').hidden = false;
  applyView();
  $('guest-deposit-title').focus();
  $('guest-deposit').scrollIntoView({ block: 'start' });
});
$('guest-deposit-cancel').addEventListener('click', () => { $('guest-deposit').hidden = true; applyView(); });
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
    applyView();
    $('guest-deposit-error').textContent = '';
    // Write-only access reads nothing back: the confirmation is the only sign the document went in.
    $('guest-status').textContent = tp('guest.deposit_sent');
    if (view.read) setThread(await call('GET', `/thread?after=${latest}`));
  } catch (e) {
    actionFailed(e, 'guest-deposit-error', 'guest.deposit_failed');
  }
});

$('guest-open-question').addEventListener('click', () => {
  $('guest-question').hidden = false;
  applyView();
  $('guest-question-text').focus();
  $('guest-question').scrollIntoView({ block: 'start' });
});
$('guest-question-cancel').addEventListener('click', () => { $('guest-question').hidden = true; applyView(); });
$('guest-question').addEventListener('submit', async (ev) => {
  ev.preventDefault();
  const text = $('guest-question-text').value.trim();
  if (!text) return;
  try {
    await call('POST', '/ask', { content: text });
    $('guest-question').reset();
    $('guest-question').hidden = true;
    applyView();
    $('guest-question-error').textContent = '';
    $('guest-status').textContent = tp('guest.question_sent');
  } catch (e) {
    actionFailed(e, 'guest-question-error', 'guest.question_failed');
  }
});

chooseLanguage().then(() => {
  if (token) startUp();
  else if (linkCode()) show('guest-entry');
  else closed();
});
