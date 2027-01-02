
import { ago, api, h, when } from '../core/core.ts';
import { bindMenu, positionFloatingMenu } from '../core/menu.ts';
import { t as tr } from '../i18n/i18n.ts';
import { tn, tp } from '../i18n/i18n-pure.ts';
import {
  brandItems, brandOf, clickGesture, isFolded, isNew, MARKS, NOTE_MAX,
  seenAfterReading, sinceDays,
} from './thread-sections-pure.ts';

const CMP_STORE = 'odea.cmp.';
const SEEN_KEY = 'odea.vu';
const SECTIONS_PREFIX = 'odea.sections.';

let cachedStorage: Storage | null = null;
let seenCache: Record<string, number> | null = null;
const sectionsCache = new Map<string, Record<string, boolean>>();
const boundStorageTargets = new WeakSet<object>();

function currentStorage(): Storage | null {
  try { return typeof localStorage !== 'undefined' ? localStorage : null; } catch (e) { return null; }
}

function onStorageEvent(ev: StorageEvent): void {
  if (!ev.key || ev.key === SEEN_KEY) seenCache = null;
  if (!ev.key) sectionsCache.clear();
  else if (ev.key.startsWith(SECTIONS_PREFIX)) sectionsCache.delete(ev.key.slice(SECTIONS_PREFIX.length));
}

function syncStorageCache(): void {
  const storage = currentStorage();
  if (storage !== cachedStorage) {
    cachedStorage = storage;
    seenCache = null;
    sectionsCache.clear();
  }
  if (typeof window !== 'undefined' && typeof window.addEventListener === 'function' && !boundStorageTargets.has(window)) {
    boundStorageTargets.add(window);
    window.addEventListener('storage', onStorageEvent);
  }
}

export function threadDraft(tid: number): string {
  try { return localStorage.getItem(CMP_STORE + tid) || ''; } catch (e) { return ''; }
}

export function keepThread(tid: number, v: string) {
  try {
    if (v) localStorage.setItem(CMP_STORE + tid, v);
    else localStorage.removeItem(CMP_STORE + tid);
  } catch (e) {}
}

function readJson<T>(key: string, fallback: T): T {
  try { return JSON.parse(localStorage.getItem(key) || 'null') || fallback; } catch (e) { return fallback; }
}

function writeJson(key: string, v: unknown) {
  try { localStorage.setItem(key, JSON.stringify(v)); } catch (e) {}
}

function readSeen(): Record<string, number> {
  syncStorageCache();
  if (seenCache === null) seenCache = (readJson(SEEN_KEY, {}) as Record<string, number>);
  return seenCache;
}

function seenUpTo(tid: number): number {
  return readSeen()[tid] || 0;
}

export function markSeen(tid: number, mid: number) {
  if (!mid) return;
  const seen = readSeen();
  const after = seenAfterReading(seen[tid], mid);
  if (after !== (seen[tid] || 0)) { seen[tid] = after; writeJson(SEEN_KEY, seen); }
}

export function markRead(tid: number, mid: number) { markSeen(tid, mid); }

export function tracked(): number[] { return readJson('odea.suivis', []); }

export function isTracking(tid: number): boolean { return tracked().includes(tid); }

export function toggleTracking(tid: number) {
  const l = tracked();
  writeJson('odea.suivis', l.includes(tid) ? l.filter((x) => x !== tid) : [...l, tid]);
}

let handleHuman: string | null = null;

export function setHuman(login: string | null | undefined) {
  handleHuman = login ? `${String(login)}@odea` : null;
}

export function getHumanHandle(): string | null {
  return handleHuman;
}

export function unreadThread(tid: number, threadOrId: object | number | null | undefined): boolean {
  const thread = threadOrId && typeof threadOrId === 'object' ? threadOrId : { last_message_id: threadOrId };
  return isNew(thread, seenUpTo(tid), handleHuman);
}

export function newPill(tid: number, threadOrId: object | number | null | undefined, strong?: boolean): HTMLElement | null {
  if (!unreadThread(tid, threadOrId)) return null;
  return h('span', {
    class: 'nouveau' + (strong ? ' fort' : ''),
    title: tp('fil.new_since_tip'),
    text: strong ? tr('threads.new_badge') : '',
  });
}

function prefsSections(screen: string): Record<string, boolean> {
  syncStorageCache();
  const cached = sectionsCache.get(screen);
  if (cached) return cached;
  const loaded = readJson<Record<string, boolean>>(SECTIONS_PREFIX + screen, {});
  sectionsCache.set(screen, loaded);
  return loaded;
}

export function saveFold(screen: string, key: string, folded: boolean): void {
  const next = { ...prefsSections(screen), [key]: folded };
  sectionsCache.set(screen, next);
  writeJson(SECTIONS_PREFIX + screen, next);
}

export function foldedSection(s: { key: string, foldedByDefault?: boolean }, screen: string): boolean { return isFolded(s, prefsSections(screen)); }

const TRACES: Record<string, string[]> = {
  epingle: ['M10.2 1.6 14.4 5.8 12.9 6.4 10.6 8.7 10.9 11.6 9.9 12.6 7 9.7 3.1 13.6 2.4 12.9 6.3 9 3.4 6.1 4.4 5.1 7.3 5.4 9.6 3.1Z'],
  attente: ['M4 2h8M4 14h8', 'M5 2.2v1.6c0 1.6 3 3 3 4.2 0-1.2 3-2.6 3-4.2V2.2M5 13.8v-1.6c0-1.6 3-3 3-4.2 0 1.2 3 2.6 3 4.2v1.6'],
  fond: ['M8 2.5 14 5.5 8 8.5 2 5.5Z', 'M2 8.5 8 11.5 14 8.5', 'M2 11 8 14 14 11'],
};

function icMark(kind: string, full: boolean): SVGSVGElement {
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

function icMarkSection(key: string): SVGSVGElement | null {
  const m = MARKS.find((x) => x.section === key);
  return m ? icMark(m.kind, true) : null;
}

export function sectionHeader(s: { key: string, title?: string, foldedByDefault?: boolean, unread?: number, items?: unknown[] }, screen: string, after: () => void, shown?: { folded: boolean, press: () => void }): HTMLElement {
  const folded = shown ? shown.folded : foldedSection(s, screen);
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
    if (shown) { shown.press(); return; }
    saveFold(screen, s.key, !folded);
    after();
  });
  return b;
}

export function waitingLine(t: { mark?: { kind?: string, since?: string, depuis?: string, note?: string|null }|null } | null | undefined, cls: string): HTMLElement | null {
  if (brandOf(t) !== 'attente') return null;
  const m = (t && t.mark) || {};
  const at = m.since || m.depuis;
  const since = sinceDays(at, Date.now());
  return h('div', { class: cls, title: at ? tp('fil.waiting_since', { quand: when(at) }) : undefined },
    h('span', { class: 'note', text: m.note ? tp('fil.waiting_for_note', { note: m.note }) : tp('fil.waiting_lower') }),
    since ? h('span', { class: 'depuis', text: since }) : null);
}

let markMenuCtrl: ReturnType<typeof bindMenu> | null = null;
let markMenuAnchor: HTMLElement | null = null;

function openMenuMark(anchor: HTMLElement, t: { mark?: { kind?: string, note?: string|null }|null }, putDown: (kind: string | null, note: string | null) => Promise<void>) {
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
  const act = async (kind: string | null, note: string | null) => {
    status.textContent = '';
    el.classList.add('busy');
    try {
      await putDown(kind, note);
      ctrl.close(false);
    } catch (e) {
      const err = (e as { status?: number, body?: { why?: string } });
      el.classList.remove('busy');
      if (err.status !== 401) status.textContent = (err.body && err.body.why) || tp('fil.gesture_refused');
    }
  };
  const field = (h('input', {
    class: 'mq-note',
    type: 'text',
    maxlength: String(NOTE_MAX),
    placeholder: tp('fil.waiting_ph'),
    'aria-label': tp('fil.waiting_aria'),
    value: (t.mark && t.mark.note) || '',
  }) as HTMLInputElement);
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
  el.addEventListener('click', (ev: MouseEvent) => ev.stopPropagation());
  document.body.appendChild(el);
  markMenuCtrl = ctrl;
  markMenuAnchor = anchor;
  ctrl.open({ trigger: anchor, focus: false });
  positionFloatingMenu(el, anchor, { maxWidth: 280, fallbackHeight: 160 });
  ctrl.focusFirst();
}

export function pin(tid: number, t: { mark?: { kind?: string, note?: string|null }|null }): HTMLElement {
  const kind = brandOf(t);
  const names: Record<string, string> = { epingle: 'fil.mark_pinned', attente: 'fil.mark_waiting', fond: 'fil.mark_background' };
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
  const putDown = async (k: string | null, note: string | null) => {
    if (k === null) await api('DELETE', `/api/v3/ui/threads/${tid}/pin`);
    else await api('PUT', `/api/v3/ui/threads/${tid}/pin`, { kind: k, note: k === 'attente' ? note : null });
  };
  const toggle = (ev: Event) => {
    ev.stopPropagation();
    ev.preventDefault();
    if (markMenuCtrl && markMenuCtrl.isOpen() && markMenuAnchor === s) {
      markMenuCtrl.close(true);
      return;
    }
    openMenuMark(s, t, putDown);
  };
  s.addEventListener('click', toggle);
  s.addEventListener('keydown', (ev: KeyboardEvent) => {
    if (ev.key === 'Enter' || ev.key === ' ' || ev.key === 'ArrowDown') toggle(ev);
  });
  return s;
}
