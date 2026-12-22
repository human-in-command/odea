/*
 * Odea v2 — thread-cards.js:
 * Leaf thread card/row helpers below `threads/thread.js` and `for-you*.js`:
 * browser-local drafts, read-state, tracked threads, section folding, unread pills,
 * waiting line, and the pushpin marks menu (`pin`).
 *
 * Native ES module, no build tool; leaf module with no import of `thread.js` or `for-you*.js`.
 */

import { ago, api, h, when } from '../core/core.js';
import { bindMenu, positionFloatingMenu } from '../core/menu.js';
import { t as tr } from '../i18n/i18n.js';
import { tn, tp } from '../i18n/i18n-pure.js';
import {
  brandItems, brandOf, clickGesture, isFolded, isNew, MARKS, NOTE_MAX,
  seenAfterReading, sinceDays,
} from './thread-sections-pure.js';

const CMP_STORE = 'odea.cmp.';

/**
 * @param {number} tid
 * @returns {string}
 */
export function threadDraft(tid) {
  try { return localStorage.getItem(CMP_STORE + tid) || ''; } catch (e) { return ''; }
}

/**
 * @param {number} tid
 * @param {string} v
 */
export function keepThread(tid, v) {
  try {
    if (v) localStorage.setItem(CMP_STORE + tid, v);
    else localStorage.removeItem(CMP_STORE + tid);
  } catch (e) { /* in memory */ }
}

/**
 * @template T
 * @param {string} key
 * @param {T} fallback
 * @returns {T}
 */
function readJson(key, fallback) {
  try { return JSON.parse(localStorage.getItem(key) || 'null') || fallback; } catch (e) { return fallback; }
}

/**
 * @param {string} key
 * @param {unknown} v
 */
function writeJson(key, v) {
  try { localStorage.setItem(key, JSON.stringify(v)); } catch (e) { /* memory */ }
}

/**
 * @param {number} tid
 * @returns {number}
 */
function seenUpTo(tid) {
  const seen = /** @type {Record<string, number>} */ (readJson('odea.vu', {}));
  return seen[tid] || 0;
}

/**
 * @param {number} tid
 * @param {number} mid
 */
export function markSeen(tid, mid) {
  if (!mid) return;
  const seen = /** @type {Record<string, number>} */ (readJson('odea.vu', {}));
  const after = seenAfterReading(seen[tid], mid);
  if (after !== (seen[tid] || 0)) { seen[tid] = after; writeJson('odea.vu', seen); }
}

/**
 * Writing in the thread counts as reading up to that message.
 * @param {number} tid
 * @param {number} mid
 */
export function markRead(tid, mid) { markSeen(tid, mid); }

/** @returns {number[]} */
export function tracked() { return readJson('odea.suivis', []); }

/**
 * @param {number} tid
 * @returns {boolean}
 */
export function isTracking(tid) { return tracked().includes(tid); }

/** @param {number} tid */
export function toggleTracking(tid) {
  const l = tracked();
  writeJson('odea.suivis', l.includes(tid) ? l.filter((x) => x !== tid) : [...l, tid]);
}

/** @type {string | null} */
let handleHuman = null;

/** @param {string | null | undefined} login */
export function setHuman(login) {
  handleHuman = login ? `${String(login)}@odea` : null;
}

/** @returns {string | null} */
export function getHumanHandle() {
  return handleHuman;
}

/**
 * Does the thread have unread messages (in THIS browser)?
 * @param {number} tid
 * @param {object | number | null | undefined} threadOrId
 * @returns {boolean}
 */
export function unreadThread(tid, threadOrId) {
  const thread = threadOrId && typeof threadOrId === 'object' ? threadOrId : { last_message_id: threadOrId };
  return isNew(thread, seenUpTo(tid), handleHuman);
}

/**
 * The "new" dot: strong for the user's/followed threads, discreet for others, null if read.
 * @param {number} tid
 * @param {object | number | null | undefined} threadOrId
 * @param {boolean} [strong]
 * @returns {HTMLElement | null}
 */
export function newPill(tid, threadOrId, strong) {
  if (!unreadThread(tid, threadOrId)) return null;
  return h('span', {
    class: 'nouveau' + (strong ? ' fort' : ''),
    title: tp('fil.new_since_tip'),
    text: strong ? tr('threads.new_badge') : '',
  });
}

/**
 * @param {string} screen
 * @returns {Record<string, boolean>}
 */
function prefsSections(screen) { return readJson('odea.sections.' + screen, {}); }

/**
 * @param {{ key: string, foldedByDefault?: boolean }} s
 * @param {string} screen
 * @returns {boolean}
 */
export function foldedSection(s, screen) { return isFolded(s, prefsSections(screen)); }

/** @type {Record<string, string[]>} */
const TRACES = {
  epingle: ['M10.2 1.6 14.4 5.8 12.9 6.4 10.6 8.7 10.9 11.6 9.9 12.6 7 9.7 3.1 13.6 2.4 12.9 6.3 9 3.4 6.1 4.4 5.1 7.3 5.4 9.6 3.1Z'],
  attente: ['M4 2h8M4 14h8', 'M5 2.2v1.6c0 1.6 3 3 3 4.2 0-1.2 3-2.6 3-4.2V2.2M5 13.8v-1.6c0-1.6 3-3 3-4.2 0 1.2 3 2.6 3 4.2v1.6'],
  fond: ['M8 2.5 14 5.5 8 8.5 2 5.5Z', 'M2 8.5 8 11.5 14 8.5', 'M2 11 8 14 14 11'],
};

/**
 * @param {string} kind
 * @param {boolean} full
 * @returns {SVGSVGElement}
 */
function icMark(kind, full) {
  const NS = 'http://www.w3.org/2000/svg';
  const svg = document.createElementNS(NS, 'svg');
  svg.setAttribute('viewBox', '0 0 16 16');
  svg.setAttribute('width', '13');
  svg.setAttribute('height', '13');
  svg.setAttribute('aria-hidden', 'true');
  svg.setAttribute('class', 'ic-mark ic-' + kind);
  for (const d of TRACES[kind]) {
    const p = document.createElementNS(NS, 'path');
    p.setAttribute('d', d);
    p.setAttribute('fill', kind === 'epingle' && full ? 'currentColor' : 'none');
    p.setAttribute('stroke', 'currentColor');
    p.setAttribute('stroke-width', '1.3');
    p.setAttribute('stroke-linejoin', 'round');
    p.setAttribute('stroke-linecap', 'round');
    svg.appendChild(p);
  }
  return svg;
}

/**
 * @param {string} key
 * @returns {SVGSVGElement | null}
 */
function icMarkSection(key) {
  const m = MARKS.find((x) => x.section === key);
  return m ? icMark(m.kind, true) : null;
}

/**
 * Collapsible section header with chevron, mark icon, thread count, and unread dot.
 * @param {{ key: string, title?: string, foldedByDefault?: boolean, unread?: number, items?: unknown[] }} s
 * @param {string} screen
 * @param {() => void} after
 * @returns {HTMLElement}
 */
export function sectionHeader(s, screen, after) {
  const folded = foldedSection(s, screen);
  const unreadCount = s.unread || 0;
  const point = folded && unreadCount > 0;
  const b = h('button', {
    class: 'fsec' + (folded ? ' replie' : ''),
    type: 'button',
    'aria-expanded': folded ? 'false' : 'true',
    dataset: { sec: s.key },
    title: point ? tp('fil.n_unread', { n: unreadCount, fils: tn('ev.n_threads', unreadCount) }) : undefined,
  },
  h('span', { class: 'fsec-chevron', 'aria-hidden': 'true', text: folded ? '▸' : '▾' }),
  icMarkSection(s.key),
  h('span', { class: 'fsec-titre', text: tr('threads.sec_' + s.key) || s.title }),
  h('span', { class: 'fsec-n', text: `· ${(s.items || []).length}` }),
  point ? h('span', { class: 'nouveau', 'aria-label': tp('fil.unread') }) : null,
  s.key === 'calmes' ? h('span', { class: 'fsec-hint', text: '> 24 h' }) : null);
  b.addEventListener('click', () => {
    const p = prefsSections(screen);
    p[s.key] = !folded;
    writeJson('odea.sections.' + screen, p);
    after();
  });
  return b;
}

/**
 * The waiting line of a "Waiting" thread: the note and since when, or null.
 * @param {{ mark?: { kind?: string, since?: string, depuis?: string, note?: string|null }|null } | null | undefined} t
 * @param {string} cls
 * @returns {HTMLElement | null}
 */
export function waitingLine(t, cls) {
  if (brandOf(t) !== 'attente') return null;
  const m = (t && t.mark) || {};
  const at = m.since || m.depuis;
  const since = sinceDays(at, Date.now());
  return h('div', { class: cls, title: at ? tp('fil.waiting_since', { quand: when(at) }) : undefined },
    h('span', { class: 'note', text: m.note ? tp('fil.waiting_for_note', { note: m.note }) : tp('fil.waiting_lower') }),
    since ? h('span', { class: 'depuis', text: since }) : null);
}

// -- the pushpin marks menu ---------------------------------------------------------------

/** @type {ReturnType<typeof bindMenu> | null} */
let markMenuCtrl = null;
/** @type {HTMLElement | null} */
let markMenuAnchor = null;

/**
 * @param {HTMLElement} anchor
 * @param {{ mark?: { kind?: string, note?: string|null }|null }} t
 * @param {(kind: string | null, note: string | null) => Promise<void>} putDown
 */
function openMenuMark(anchor, t, putDown) {
  if (markMenuCtrl) markMenuCtrl.close(false);
  const currentOne = brandOf(t);
  const el = h('div', { class: 'gs-menu mq-menu', role: 'menu', 'aria-label': tp('fil.thread_mark') },
    h('div', { class: 'gs-menu-title', text: tp('fil.thread_mark') }));
  const status = h('div', { class: 'gs-help err', role: 'status' });
  const ctrl = bindMenu({
    trigger: anchor,
    panel: el,
    itemSelector: '.mq-item',
    focusSelector: '.mq-item.coche, .mq-item',
    portal: true,
    closeOnItemClick: false,
    closeOnScroll: true,
    closeOnResize: true,
    removeOnClose: true,
    bindTriggerClick: false,
    bindTriggerKeyDown: false,
    onClose: () => {
      if (markMenuCtrl === ctrl) {
        markMenuCtrl = null;
        markMenuAnchor = null;
      }
    },
  });
  /**
   * @param {string | null} kind
   * @param {string | null} note
   */
  const act = async (kind, note) => {
    status.textContent = '';
    el.classList.add('busy');
    try {
      await putDown(kind, note);
      ctrl.close(false);
    } catch (e) {
      const err = /** @type {{ status?: number, body?: { why?: string } }} */ (e);
      el.classList.remove('busy');
      if (err.status !== 401) status.textContent = (err.body && err.body.why) || tp('fil.gesture_refused');
    }
  };
  const field = /** @type {HTMLInputElement} */ (h('input', {
    class: 'mq-note',
    type: 'text',
    maxlength: String(NOTE_MAX),
    placeholder: tp('fil.waiting_ph'),
    'aria-label': tp('fil.waiting_aria'),
    value: (t.mark && t.mark.note) || '',
  }));
  const validate = h('button', { class: 'chip on', type: 'button', text: tp('fil.set') });
  const formNote = h('div', { class: 'mq-form', hidden: true }, field,
    h('div', { class: 'mq-form-act' }, validate,
      h('span', { class: 'mq-compte', text: tp('fil.chars_at_most', { max: NOTE_MAX }) })));
  validate.addEventListener('click', () => act('attente', field.value));
  field.addEventListener('keydown', (ev) => {
    if (ev.key === 'Enter') { ev.preventDefault(); act('attente', field.value); }
  });
  for (const it of brandItems(currentOne)) {
    const b = h('button', {
      class: 'gs-item mq-item' + (it.checked ? ' coche' : ''),
      type: 'button',
      role: 'menuitemradio',
      'aria-checked': it.checked ? 'true' : 'false',
    },
    h('span', { class: 'gs-label' }, it.kind ? icMark(it.kind, true) : null, it.action,
      it.checked ? h('span', { class: 'mq-coche', text: '✓', 'aria-hidden': 'true' }) : null),
    h('span', { class: 'gs-help', text: it.help }));
    b.addEventListener('click', () => {
      const k = clickGesture(it);
      if (k === 'attente') {
        formNote.hidden = false;
        positionFloatingMenu(el, anchor, { maxWidth: 280, fallbackHeight: 160 });
        field.focus();
        return;
      }
      act(k, null);
    });
    el.appendChild(b);
    if (it.kind === 'attente') el.appendChild(formNote);
  }
  el.appendChild(status);
  el.addEventListener('click', (/** @type {MouseEvent} */ ev) => ev.stopPropagation());
  document.body.appendChild(el);
  markMenuCtrl = ctrl;
  markMenuAnchor = anchor;
  ctrl.open({ trigger: anchor, focus: false });
  positionFloatingMenu(el, anchor, { maxWidth: 280, fallbackHeight: 160 });
  ctrl.focusFirst();
}

/**
 * The pushpin of a thread row opening the marks menu.
 * @param {number} tid
 * @param {{ mark?: { kind?: string, note?: string|null }|null }} t
 * @returns {HTMLElement}
 */
export function pin(tid, t) {
  const kind = brandOf(t);
  /** @type {Record<string, string>} */
  const names = { epingle: 'fil.mark_pinned', attente: 'fil.mark_waiting', fond: 'fil.mark_background' };
  const name = kind ? names[kind] : undefined;
  const label = name ? tp('fil.mark_of', { nom: tp(name) }) : tp('fil.mark_thread');
  const s = h('span', {
    class: 'tpin' + (kind ? ` on mq-${kind}` : ''),
    role: 'button',
    tabindex: '0',
    'aria-haspopup': 'menu',
    'aria-expanded': 'false',
    'aria-label': label,
    title: label,
  },
  icMark(kind || 'epingle', !!kind));
  /**
   * @param {string | null} k
   * @param {string | null} note
   */
  const putDown = async (k, note) => {
    if (k === null) await api('DELETE', `/api/v3/ui/threads/${tid}/pin`);
    else await api('PUT', `/api/v3/ui/threads/${tid}/pin`, { kind: k, note: k === 'attente' ? note : null });
  };
  /** @param {Event} ev */
  const toggle = (ev) => {
    ev.stopPropagation();
    ev.preventDefault();
    if (markMenuCtrl && markMenuCtrl.isOpen() && markMenuAnchor === s) {
      markMenuCtrl.close(true);
      return;
    }
    openMenuMark(s, t, putDown);
  };
  s.addEventListener('click', toggle);
  s.addEventListener('keydown', (/** @type {KeyboardEvent} */ ev) => {
    if (ev.key === 'Enter' || ev.key === ' ' || ev.key === 'ArrowDown') toggle(ev);
  });
  return s;
}
