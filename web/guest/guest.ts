// Invite code stays in the URL fragment (#agp-...) until "Enter" is clicked so link previews
// do not consume the single-use code (#1741).

import { effectiveLanguage, languageLocale, loadLanguage, readLanguage, setAppLanguage, tp } from '/static/js/i18n/i18n-pure.ts';
import { forgetToken, storeToken, takeToken } from './guest-token-pure.ts';
import { attachmentShown, callAllowed, guestPageView, systemLineKey } from './guest-page-pure.ts';
import type { GuestAttachment, GuestRights } from './guest-page-pure.ts';

type ErrorBody = { error?: string; why?: string };
type GuestMessage = {
  id: number;
  type?: string;
  mine?: boolean;
  author: string;
  kind?: string;
  at: string;
  content?: string | null;
  event?: string;
  document?: { id: string; title?: string };
  attachment?: GuestAttachment | null;
};
type GuestDocumentSummary = { id: string; title: string; author?: string; at: string };
type GuestThreadPayload = {
  token?: string;
  permissions?: string;
  allowed?: string[] | null;
  closed?: boolean;
  subject?: string;
  thread?: number;
  thread_id?: number;
  help?: string;
  name?: string;
  expires_on?: string;
  older?: boolean;
  messages?: GuestMessage[];
  last?: number;
  documents?: GuestDocumentSummary[];
  documents_total?: number;
  more_remaining?: boolean;
};
type GuestMePayload = { permissions?: string; thread_id?: number; name?: string; expires_on?: string };
type GuestDocumentPayload = { title: string; content: string; attachments?: GuestAttachment[] };

const API = '/api/v3/gateway';
const HEADER = 'X-Odea-Gateway';
const $ = <T extends HTMLElement = HTMLElement>(id: string) => document.getElementById(id) as T;

let token = read();
let latest = 0;
let inWaiting = false;
let redrawing = false;
let section = '';
let rights: GuestRights = { permissions: '', allowed: null, closed: undefined };
let view = guestPageView(rights);
let head = { subject: '', thread: 0, help: '' };
let who = { name: '', expires_on: '' };

function read() { try { return takeToken(localStorage); } catch (e) { return ''; } }
function keep(j: string) { try { if (j) storeToken(localStorage, j); else forgetToken(localStorage); } catch (e) {} }

class Refusal extends Error {
  declare status: number;
  declare corps: ErrorBody | null;
  constructor(status: number, body: ErrorBody | null) { super((body && body.why) || `Erreur ${status}`); this.status = status; this.corps = body; }
}

// A call the rights do not open is not sent at all (#1741): the page would only be refused.
function ensureAllowed(methodName: string, filePath: string) {
  if (!callAllowed(view.calls, methodName, filePath)) {
    throw new Refusal(0, { error: 'not_allowed', why: tp('guest.not_allowed') });
  }
}

async function call<T = Record<string, unknown>>(methodName: string, filePath: string, body?: unknown): Promise<T> {
  ensureAllowed(methodName, filePath);
  const headers: Record<string, string> = {};
  if (token) headers[HEADER] = token;
  if (body !== undefined) headers['Content-Type'] = 'application/json';
  const r = await fetch(API + filePath, { method: methodName, headers, cache: 'no-store',
    body: body === undefined ? undefined : JSON.stringify(body) });
  let data: (T & ErrorBody) | null = null;
  try { data = await r.json(); } catch (e) { data = null; }
  if (!r.ok) throw new Refusal(r.status, data);
  return data as T;
}

type ElAttrs = Record<string, string | EventListener | undefined> | null;

function el<K extends keyof HTMLElementTagNameMap>(tag: K, attrs: ElAttrs, ...children: (Node | string | null | undefined)[]): HTMLElementTagNameMap[K] {
  const n = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (k === 'text') n.textContent = v as string;
    else if (k === 'class') n.className = v as string;
    else if (k.startsWith('on')) n.addEventListener(k.slice(2), v as EventListener);
    else n.setAttribute(k, v as string);
  }
  for (const e of children) if (e != null) n.append(e);
  return n;
}

async function fetchFile(id: number): Promise<Blob> {
  const filePath = `/attachments/${id}`;
  ensureAllowed('GET', filePath);
  const r = await fetch(API + filePath, { headers: { [HEADER]: token }, cache: 'no-store' });
  if (!r.ok) throw new Refusal(r.status, await r.json().catch(() => null));
  return r.blob();
}

function dataURL(blob: Blob) {
  return new Promise<string>((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(reader.result as string);
    reader.onerror = () => reject(reader.error);
    reader.readAsDataURL(blob);
  });
}

function fileFailed(e: unknown, box: HTMLElement, name: string) {
  if ((e as Refusal).status === 401) { closed(); return; }
  box.append(el('p', { class: 'guest-error', role: 'alert', text: tp('guest.attachment_failed', { name: name }) }));
}

async function download(file: GuestAttachment, box: HTMLElement) {
  const name = file.name || String(file.id);
  box.querySelector('.guest-error')?.remove();
  try {
    const blob = new Blob([await fetchFile(file.id)], { type: 'application/octet-stream' });
    const href = URL.createObjectURL(blob);
    el('a', { href, download: name }).click();
    setTimeout(() => URL.revokeObjectURL(href), 60000);
  } catch (e) { fileFailed(e, box, name); }
}

async function showImage(file: GuestAttachment, box: HTMLElement) {
  const name = file.name || String(file.id);
  try {
    const src = await dataURL(await fetchFile(file.id));
    box.prepend(el('img', { class: 'guest-image', src, alt: name }));
  } catch (e) { fileFailed(e, box, name); }
}

function fileEl(file: GuestAttachment) {
  const box = el('div', { class: 'guest-file' });
  box.append(el('button', { class: 'guest-link', type: 'button', text: tp('guest.attachment_download', { name: file.name || file.id }),
    onclick: () => { download(file, box); } }));
  if (attachmentShown(file) === 'image') showImage(file, box);
  return box;
}

// Render minimal Markdown via textContent only; never inject HTML from thread messages.
function online(text: string) {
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

let language = '';
let fmt: Intl.DateTimeFormat | null = null;

async function chooseLanguage() {
  let server: string | null = null;
  try { server = (await (await fetch('/api/v3/ui/session', { cache: 'no-store' })).json()).lang; } catch (e) {}
  let storage: Storage | null = null;
  try { storage = window.localStorage; } catch (e) {}
  language = effectiveLanguage(readLanguage(storage), navigator.language, server);
  await loadLanguage(language);
  setAppLanguage(language);
  fmt = new Intl.DateTimeFormat(languageLocale(language), { dateStyle: 'short', timeStyle: 'short' });
  document.documentElement.lang = language;
  for (const n of document.querySelectorAll<HTMLElement>('[data-i18n]')) n.textContent = tp(n.dataset.i18n!);
  for (const n of document.querySelectorAll<HTMLInputElement | HTMLTextAreaElement>('[data-i18n-ph]')) n.placeholder = tp(n.dataset.i18nPh!);
  for (const n of document.querySelectorAll<HTMLElement>('[data-i18n-aria]')) n.setAttribute('aria-label', tp(n.dataset.i18nAria!));
  for (const n of document.querySelectorAll<HTMLElement>('[data-i18n-title]')) n.title = tp(n.dataset.i18nTitle!);
}

const whenAt = (iso: string | undefined) => {
  try {
    const activeFmt = fmt || new Intl.DateTimeFormat(languageLocale(language), { dateStyle: 'short', timeStyle: 'short' });
    return activeFmt.format(new Date(iso!));
  } catch (e) { return iso || ''; }
};

function show(next: string) {
  section = next;
  for (const id of ['guest-entry', 'guest-closed', 'guest-thread']) $(id).hidden = id !== next;
  applyView();
}

function closed() {
  token = ''; keep('');
  setRights({ permissions: '', allowed: null, closed: undefined });
  // Expired session with a fresh #agp- code in the URL: offer entry instead of closed screen.
  show(linkCode() ? 'guest-entry' : 'guest-closed');
}

function setRights(patch: GuestRights) {
  rights = { ...rights, ...patch };
  view = guestPageView(rights);
  applyView();
}

function absorb(f: GuestThreadPayload) {
  setRights({
    permissions: f.permissions || rights.permissions,
    allowed: Array.isArray(f.allowed) ? f.allowed : rights.allowed,
    closed: typeof f.closed === 'boolean' ? f.closed : rights.closed,
  });
}

// /me omits allowed/closed; keep cached allowed only while permissions stays the same so mode
// changes fall back to the mode matrix.
function absorbMe(me: GuestMePayload) {
  const sameMode = me.permissions === rights.permissions;
  setRights({ permissions: me.permissions || '', allowed: sameMode ? rights.allowed : null });
  setHeader({ thread_id: me.thread_id });
  setWho(me);
}

function applyView() {
  const thread = section === 'guest-thread';
  if (!thread || !view.deposit) $('guest-deposit').hidden = true;
  if (!thread || !view.ask) $('guest-question').hidden = true;
  // Hide the fixed footer bar while a modal form is open so it cannot cover form buttons.
  const formOpen = !$('guest-deposit').hidden || !$('guest-question').hidden;
  $('guest-compose').hidden = !thread || formOpen || !(view.write || view.deposit || view.ask);
  $<HTMLTextAreaElement>('guest-text').hidden = $<HTMLButtonElement>('guest-send').hidden = !view.write;
  $<HTMLTextAreaElement>('guest-text').disabled = $<HTMLButtonElement>('guest-send').disabled = !view.writeEnabled;
  $<HTMLButtonElement>('guest-open-deposit').hidden = !view.deposit;
  $<HTMLButtonElement>('guest-open-deposit').disabled = !view.depositEnabled;
  $<HTMLButtonElement>('guest-open-question').hidden = !view.ask;
  $<HTMLButtonElement>('guest-open-question').disabled = !view.askEnabled;
  $('guest-messages').hidden = $('guest-docs').hidden = !view.read;
  $('guest-notice').hidden = !view.notice;
  $('guest-notice').textContent = view.notice ? tp(view.notice) : '';
  $('guest-can').replaceChildren(...view.helpKeys.map((k) => el('li', { text: tp(k) })));
  renderWho();
}

function setHeader(f: GuestThreadPayload) {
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

function setWho(f: GuestThreadPayload | GuestMePayload) {
  who = { name: f.name ?? who.name, expires_on: f.expires_on ?? who.expires_on };
  renderWho();
}

function renderWho() {
  $('guest-who').textContent = tp('guest.you', { nom: who.name, quand: whenAt(who.expires_on) })
    + (view.closed ? tp('guest.read_only') : '');
}

function messageEl(m: GuestMessage) {
  const cls = ['guest-message', m.type === 'system' ? 'system' : '', m.mine ? 'mine' : ''].join(' ').trim();
  const eventKey = systemLineKey(m.event);
  return el('li', { class: cls, id: `m${m.id}` },
    el('div', { class: 'guest-message-head' },
      el('b', { text: m.author }),
      m.kind === 'guest' ? el('span', { class: 'guest-tag', text: tp('msg.guest') }) : null,
      el('span', { text: whenAt(m.at) })),
    el('div', { class: 'guest-message-body' }, m.content == null ? tp('guest.erased') : online(eventKey ? tp(eventKey) : m.content)),
    m.document ? el('button', { class: 'guest-link', type: 'button', text: tp('guest.doc_ref', { titre: m.document.title || m.document.id }),
      onclick: () => openDoc(m.document!.id) }) : null,
    m.attachment ? fileEl(m.attachment) : null);
}

function setThread(f: GuestThreadPayload) {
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
  // Advance cursor using f.last even for unread/unshown server lines.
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

async function openDoc(id: string) {
  try {
    const d = await call<GuestDocumentPayload>('GET', `/documents/${id}`);
    $<HTMLDetailsElement>('guest-docs').open = true;
    $('guest-doc-title').textContent = d.title;
    $('guest-doc-content').textContent = d.content;
    $('guest-doc-files').replaceChildren(...(d.attachments || []).map(fileEl));
    $('guest-doc').hidden = false;
    $('guest-doc').scrollIntoView({ block: 'start' });
  } catch (e) { if ((e as Refusal).status === 401) closed(); }
}

async function load() {
  let remainder: boolean | undefined = true;
  while (remainder) remainder = setThread(await call<GuestThreadPayload>('GET', `/thread?after=${latest}`));
}

const denied = (e: Refusal) => e.status === 403 && !!e.corps && e.corps.error === 'gateway_permission_denied';
const reasonOf = (e: Refusal) => (e.corps && e.corps.why) || tp('guest.no_answer');

/**
 * Distinguish 'failed' from 'same' so a /me error retries instead of stopping the poll loop.
 */
async function reconcile(): Promise<'changed' | 'same' | 'failed'> {
  if (redrawing) return 'same';
  redrawing = true;
  try {
    const before = view.calls.join('|');
    absorbMe(await call<GuestMePayload>('GET', '/me'));
    return view.calls.join('|') !== before ? 'changed' : 'same';
  } catch (e) {
    if ((e as Refusal).status === 401) closed();
    return 'failed';
  } finally { redrawing = false; }
}

const pause = () => new Promise<void>((r) => setTimeout(r, 5000));

async function redraw() {
  if ((await reconcile()) !== 'changed') return;
  try {
    if (view.read) await load();
  } catch (e) {
    if ((e as Refusal).status === 401) { closed(); return; }
    $('guest-status').textContent = reasonOf(e as Refusal);
  }
  loop();
}

function actionFailed(e: Refusal, errorId: string, fallbackKey: string) {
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
      const f = await call<GuestThreadPayload>('GET', `/wait?after=${latest}`);
      if (setThread(f)) await load();
      $('guest-status').textContent = '';
    } catch (e) {
      if ((e as Refusal).status === 401) { closed(); break; }
      if (denied(e as Refusal)) {
        // Stop polling if /me confirms wait is still denied; retry on transient /me failure.
        const r = await reconcile();
        if (!token) break;
        if (r === 'same') { $('guest-status').textContent = reasonOf(e as Refusal); break; }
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
  // Fetch /me before /thread; transient /me errors retry without invalidating the token.
  while (token) {
    try {
      absorbMe(await call<GuestMePayload>('GET', '/me'));
      break;
    } catch (e) {
      if ((e as Refusal).status === 401) { closed(); return; }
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
    if ((e as Refusal).status === 401) { closed(); return; }
    $('guest-status').textContent = reasonOf(e as Refusal);
  }
  loop();
}

function linkCode() {
  const c = decodeURIComponent((location.hash || '').slice(1)).trim();
  return c.startsWith('agp-') ? c : '';
}

$('guest-enter').addEventListener('click', async () => {
  const code = linkCode();
  const b = $<HTMLButtonElement>('guest-enter');
  b.disabled = true;
  try {
    const r = await call<GuestThreadPayload>('POST', '/activate', { code });
    token = r.token!; keep(token);
    history.replaceState(null, '', location.pathname);  // strip consumed single-use code from URL
    setThread(r);
    await startUp();
  } catch (e) {
    if ((e as Refusal).status === 401) { history.replaceState(null, '', location.pathname); closed(); }
    else $('guest-entry-error').textContent = reasonOf(e as Refusal);
  } finally { b.disabled = false; }
});

$('guest-compose').addEventListener('submit', async (ev) => {
  ev.preventDefault();
  const text = $<HTMLTextAreaElement>('guest-text').value.trim();
  if (!text) return;
  $<HTMLButtonElement>('guest-send').disabled = true;
  try {
    await call('POST', '/messages', { content: text });
    $<HTMLTextAreaElement>('guest-text').value = '';
    $('guest-compose-error').textContent = '';
    if (view.read) {
      setThread(await call<GuestThreadPayload>('GET', `/thread?after=${latest}`));
      window.scrollTo(0, document.body.scrollHeight);
    }
  } catch (e) {
    actionFailed(e as Refusal, 'guest-compose-error', 'guest.send_failed');
  } finally { $<HTMLButtonElement>('guest-send').disabled = !view.writeEnabled; }
});

$('guest-text').addEventListener('keydown', (ev) => {
  if (ev.key === 'Enter' && (ev.ctrlKey || ev.metaKey)) { ev.preventDefault(); $<HTMLFormElement>('guest-compose').requestSubmit(); }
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
  const f = (ev.target as HTMLInputElement).files && (ev.target as HTMLInputElement).files![0];
  if (!f) return;
  $<HTMLTextAreaElement>('guest-deposit-content').value = await f.text();
  if (!$<HTMLInputElement>('guest-deposit-title').value) $<HTMLInputElement>('guest-deposit-title').value = f.name.replace(/\.[^.]+$/, '');
});
$('guest-deposit').addEventListener('submit', async (ev) => {
  ev.preventDefault();
  try {
    await call('POST', '/documents', { title: $<HTMLInputElement>('guest-deposit-title').value, content: $<HTMLTextAreaElement>('guest-deposit-content').value });
    $<HTMLFormElement>('guest-deposit').reset();
    $('guest-deposit').hidden = true;
    applyView();
    $('guest-deposit-error').textContent = '';
    // Write-only guests cannot read the thread back, so show explicit deposit confirmation.
    $('guest-status').textContent = tp('guest.deposit_sent');
    if (view.read) setThread(await call<GuestThreadPayload>('GET', `/thread?after=${latest}`));
  } catch (e) {
    actionFailed(e as Refusal, 'guest-deposit-error', 'guest.deposit_failed');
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
  const text = $<HTMLTextAreaElement>('guest-question-text').value.trim();
  if (!text) return;
  try {
    await call('POST', '/ask', { content: text });
    $<HTMLFormElement>('guest-question').reset();
    $('guest-question').hidden = true;
    applyView();
    $('guest-question-error').textContent = '';
    $('guest-status').textContent = tp('guest.question_sent');
  } catch (e) {
    actionFailed(e as Refusal, 'guest-question-error', 'guest.question_failed');
  }
});

chooseLanguage().then(() => {
  if (token) startUp();
  else if (linkCode()) show('guest-entry');
  else closed();
});
