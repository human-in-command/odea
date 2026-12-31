import { $, errorBox, h } from '../core/core.ts';
import { currentAppLanguage, tp } from '../i18n/i18n-pure.ts';
import { formatDayMonth, formatHourMinute } from '../core/formats-pure.ts';
import { t } from '../i18n/i18n.ts';
import { plainDecks } from './for-you-deck-pure.ts';
import { pastCard } from './for-you-past-card.ts';
import { PHONE, doIcon, ptReadDraft, ptState } from './for-you-shared.ts';
import { dayMark, distance, emphasis, isToday, projectColor, systemCardRows } from './for-you-frieze-pure.ts';
import { carouselPeekPose } from './for-you-shape-pure.ts';
import { tint } from './for-you-shape.ts';

export { buildEndCard, buildHistoryNodes, syncEndCardSlot, syncToolsUI } from './for-you-overview.ts';

export type Row = import('./for-you-frieze-pure.ts').Row;

function rowMeta(row: Row) {
  if (row.kind === 'system') return /^\d+$/.test(row.author) ? tp('frise.sys_count', { n: row.author }) : row.author;
  if (row.kind === 'past') {
    const who = row.by === 'you' ? tp('frise.you') : row.by === 'auto' ? tp('frise.auto') : null;
    return [who && h('b', { class: `pt-fr-by by-${row.by}`, text: who }),
      who ? ' · ' : null, row.answer || tp(row.by === 'you' || row.by === 'other' ? 'frise.answered' : `frise.by_${row.by}`)];
  }
  return [row.kind === 'reminded' && tp('frise.badge_aside_reminded'), row.deck && tp('frise.deck_mark'),
    row.rid != null && ptReadDraft(row.rid) && tp('frise.draft_mark')].filter(Boolean).join(' · ');
}

/** The hour of a row, with its day only where the day changes. */
function timeNode(row: Row, above: Row | undefined) {
  if (!row.at) return h('time', { class: 'pt-fr-time' });
  const mark = dayMark(row.at, above ? above.at : '', new Date());
  const at = new Date(row.at);
  const lang = currentAppLanguage();
  return h('time', { class: 'pt-fr-time', datetime: row.at },
    mark && h('b', { text: mark === 'yesterday' ? tp('frise.yesterday') : formatDayMonth(at, lang) }),
    formatHourMinute(at, lang));
}

export function rowNode(row: Row, index: number, { rows, selected }: { rows: Row[], selected: string | null }) {
  if (row.kind === 'head') return h('div', { class: 'pt-fr-head', dataset: { key: row.key }, role: 'presentation', text: row.title });
  const chosen = row.key === selected;
  const at = rows.findIndex((r) => r.key === selected);
  const named = row.kind === 'permission' || (row.kind !== 'system' && !!row.author);
  const sysCount = row.kind === 'system' && /^\d+$/.test(row.author) ? row.author : '';
  return h('div', { class: `pt-fr-row ${row.kind} step-${emphasis(index, at)}` + (row.by ? ` by-${row.by}` : ''),
    style: `--away:${distance(index, at)};${tint(row.color)}`,
    role: 'option', id: `pt-fr-${row.key}`, 'aria-selected': String(chosen), dataset: { key: row.key } },
  timeNode(row, rows[index - 1]),
  h('span', { class: 'pt-fr-mark', 'aria-hidden': 'true' }, h('i', {})),
  h('span', { class: 'pt-fr-text' },
    h('span', { class: 'pt-fr-who' }, named ? row.subject : row.title,
      named && row.author ? h('small', { text: row.author }) : null,
      sysCount ? h('span', { class: 'pt-fr-sys-count', text: sysCount }) : null),
    h('span', { class: 'pt-fr-q', text: named ? row.title : '' }),
    h('span', { class: 'pt-fr-meta' }, rowMeta(row))));
}

export function buildPeekNode(row: Row, slot: number, width: number, onOpen: (key: string) => void) {
  const node = (h('button', {
    class: 'p2-peek', type: 'button', onclick: () => { if (node.dataset.key) onOpen(node.dataset.key); },
  }) as HTMLButtonElement);
  syncPeekNode(node, row, slot, width);
  return node;
}

function peekTag(row: Row) {
  if (row.card && !row.asks) return tp('sys.info_title');
  if (row.kind !== 'past' && (row.level === 'timed' || row.level === 'blocking')) return tp(`cad.${row.level}`);
  if (row.kind !== 'past') return row.deck ? tp('frise.deck_mark') : tp('frise.group_waiting');
  if (row.by === 'withdrawn') return tp('frise.withdrawn_tag');
  if (row.by === 'closed' || row.by === 'closed_by_you') return tp('frise.closed_tag');
  if (row.by === 'expired') return tp('frise.expired_tag');
  return row.deck ? tp('frise.deck_mark') : tp('frise.settled_tag');
}

function peekFooter(row: Row) {
  if (row.deck) {
    const n = row.deckBlocks || 0;
    const text = n > 0 ? tp(n === 1 ? 'frise.peek_doc_one' : 'frise.peek_doc_many', { n }) : (row.answer || tp('pt.deck_pill'));
    return h('span', { class: 'p2-peek-foot' }, h('span', { class: `p2-peek-pill by-${row.by || 'other'}`, text }));
  }
  if (row.kind === 'past') {
    const unchosen = row.by === 'withdrawn' || row.by === 'closed' || row.by === 'closed_by_you';
    const settled = row.by === 'expired' ? 'frise.by_expired'
      : unchosen ? (row.by === 'withdrawn' ? 'frise.by_withdrawn' : 'frise.by_closed') : 'frise.answered';
    const text = row.answer || tp(settled);
    return h('span', { class: 'p2-peek-foot' }, h('span', { class: `p2-peek-pill by-${row.by || 'other'}`, text }));
  }
  const opts = row.optionsPreview || [];
  if (row.card && !row.asks) return h('span', { class: 'p2-peek-foot' }, h('span', { class: 'p2-peek-pill', text: tp('pt.seen') }));
  if (!opts.length) return h('span', { class: 'p2-peek-foot' }, h('span', { class: 'p2-peek-pill', text: tp('pt.your_opinion') }));
  const more = (row.optionCount || opts.length) - opts.length;
  return h('span', { class: 'p2-peek-foot' },
    opts.map((opt) => h('span', { class: 'p2-peek-opt', text: opt })),
    more > 0 ? h('span', { class: 'p2-peek-more', text: tp('frise.peek_options_count', { n: row.optionCount }) }) : null);
}

function syncPeekNode(node: HTMLButtonElement, row: Row, slot: number, width: number) {
  const pose = carouselPeekPose(slot, width);
  const depth = Math.abs(slot) || 1;
  const side = pose.band === 'narrow' ? 'stack' : (slot < 0 ? 'left' : 'right');
  const kindCls = row.kind === 'past' ? 'p2-peek-past' : row.kind === 'end' ? 'p2-peek-end' : 'p2-peek-pending';
  node.className = `p2-peek p2-peek-d${depth} p2-peek-${side} ${kindCls}${row.by ? ` by-${row.by}` : ''}`
    + (row.kind === 'waiting' && row.level ? ` level-${row.level}` : '');
  node.dataset.key = row.key;
  node.dataset.side = side;
  node.setAttribute('aria-label', row.kind === 'end' ? t('pt.nothing') : (row.title || row.subject));
  const style = `--p2-x:${pose.x}px;--p2-y:${pose.y}px;--p2-scale:${pose.scale};--p2-op:${pose.opacity};`
    + (pose.strip ? `--p2-peek-strip:${pose.strip}px;` : '') + tint(row.color);
  node.style.removeProperty?.('--p2-peek-strip');
  for (const decl of style.split(';')) {
    const i = decl.indexOf(':');
    if (i > 0) node.style.setProperty(decl.slice(0, i).trim(), decl.slice(i + 1).trim());
  }
  const contentSig = JSON.stringify([row.kind, row.by || '', row.subject, row.author, row.answer || '',
    row.title, row.excerpt || '', row.optionsPreview || null, row.deckBlocks || 0, row.at, row.level || '']);
  if (node.dataset.contentSig === contentSig) return;
  node.dataset.contentSig = contentSig;
  if (row.kind === 'end') {
    node.replaceChildren(h('span', { class: 'p2-peek-body' },
      h('span', { class: 'p2-peek-tag', text: tp('pt.pile_all_done') }),
      h('span', { class: 'p2-peek-main' }, h('span', { class: 'p2-peek-sub', text: t('pt.nothing') }),
        h('span', { class: 'p2-peek-title', text: t('pt.hero_empty') }))));
    return;
  }
  const at = row.at ? new Date(row.at) : null;
  const when = at ? (isToday(row.at, new Date()) ? formatHourMinute(at, currentAppLanguage()) : formatDayMonth(at, currentAppLanguage())) : '';
  node.replaceChildren(h('span', { class: 'p2-peek-body' },
    h('span', { class: 'p2-peek-tag', text: peekTag(row) }),
    h('span', { class: 'p2-peek-head' }, h('i', { class: 'p2-peek-diamond', 'aria-hidden': 'true' }),
      h('span', { class: 'p2-peek-sub', text: row.subject || row.title })),
    (row.author || when) ? h('span', { class: 'p2-peek-author', text: [row.author, when].filter(Boolean).join(' · ') }) : null,
    h('span', { class: 'p2-peek-main' },
      h('span', { class: 'p2-peek-title', text: row.title }),
      row.excerpt ? h('span', { class: 'p2-peek-excerpt', text: row.excerpt }) : null),
    peekFooter(row)));
}

/** Reconciles peek nodes in place by (key, side) so adjacent cards glide smoothly on step. */
export function reconcilePeeks(container: HTMLElement, items: { row: Row, slot: number, side: string }[], width: number, onOpen: (key: string) => void, animateNew: boolean = false) {
  const existing = ([...container.children] as HTMLButtonElement[]);
  const byId: Map<string, HTMLButtonElement> = new Map();
  for (const child of existing) {
    const id = `${child.dataset?.key || ''}:${child.dataset?.side || ''}`;
    if (child.dataset?.key) byId.set(id, child);
  }
  const wanted = new Set(items.map((it) => `${it.row.key}:${it.side}`));
  for (const child of existing) {
    const id = `${child.dataset?.key || ''}:${child.dataset?.side || ''}`;
    if (!wanted.has(id)) child.remove();
  }
  for (const item of items) {
    const id = `${item.row.key}:${item.side}`;
    const reused = byId.get(id);
    if (reused) syncPeekNode(reused, item.row, item.slot, width);
    else {
      const created = buildPeekNode(item.row, item.slot, width, onOpen);
      if (animateNew) {
        created.classList.add('p2-peek-appear');
        created.addEventListener('animationend', () => created.classList.remove('p2-peek-appear'), { once: true });
      }
      container.appendChild(created);
    }
  }
}

export function attachAuxNav(card: HTMLElement, row: { kind: string, key: string }, { inCarousel, hasPrev, hasNext, histPast, onBack, onOpen, onMove }: { inCarousel: boolean, hasPrev: boolean, hasNext: boolean, histPast: { key: string }[],
  onBack: () => void, onOpen: (key: string) => void, onMove: (step: number) => void }) {
  const kept: Element[] = [];
  for (const old of card.querySelectorAll(':scope > .pt-actions')) {
    for (const child of [...old.children]) {
      if (!child.classList.contains('p2-back-list') && !child.classList.contains('prec') && !child.classList.contains('suiv')) {
        kept.push(child);
      }
    }
    old.remove();
  }
  if ((row.kind === 'past' || row.kind === 'reminded') && !inCarousel) {
    const idx = histPast.findIndex((r) => r.key === row.key);
    const prev = idx > 0 ? histPast[idx - 1] : null;
    const next = idx >= 0 && idx + 1 < histPast.length ? histPast[idx + 1] : null;
    card.appendChild(h('div', { class: 'pt-actions' }, ...kept,
      h('button', { class: 'pt-g p2-back-list', type: 'button', onclick: onBack }, h('span', { text: tp('te.back_list') })),
      h('button', { class: 'pt-g prec', type: 'button', disabled: !prev || null, onclick: () => { if (prev) onOpen(prev.key); } },
        h('span', { text: tp('visio.prev_img') })),
      h('button', { class: 'pt-g suiv', type: 'button', disabled: !next || null, onclick: () => { if (next) onOpen(next.key); } },
        h('span', { text: t('pt.next_card') }))));
    return;
  }
  card.appendChild(h('div', { class: 'pt-actions' }, ...kept,
    h('button', { class: 'pt-g prec', type: 'button', disabled: !hasPrev || null, onclick: () => onMove(-1) },
      h('span', { text: tp('visio.prev_img') })),
    h('button', { class: 'pt-g suiv', type: 'button', disabled: !hasNext || null, onclick: () => onMove(1) },
      h('span', { text: t('pt.next_card') }))));
}

/** Binds horizontal trackpad wheel (with anti-burst lock) and touch swipe on the stage. */
export function bindCarouselGestures(stage: HTMLElement, onMove: (step: number) => void) {
  if (stage.dataset.p2Gestures === '1' || typeof stage.addEventListener !== 'function') return;
  stage.dataset.p2Gestures = '1';
  let wheelLockUntil = 0;
  let ptrStart = (null as { id: number, x: number, y: number } | null);
  const skipTarget = (tEl: EventTarget | null) => (tEl as Element | null)?.closest?.(
    'input, textarea, select, [contenteditable], pre, code, table');

  stage.addEventListener('wheel', (ev: WheelEvent) => {
    if (skipTarget(ev.target)) return;
    if (Math.abs(ev.deltaX) < 24 || Math.abs(ev.deltaX) <= Math.abs(ev.deltaY) * 1.3) return;
    ev.preventDefault();
    const now = Date.now();
    if (now < wheelLockUntil) return;
    wheelLockUntil = now + 340;
    onMove(ev.deltaX > 0 ? 1 : -1);
  }, { passive: false });

  stage.addEventListener('pointerdown', (ev: PointerEvent) => {
    if (ev.pointerType === 'mouse' || skipTarget(ev.target)) { ptrStart = null; return; }
    if (PHONE.matches && (ev.target as Element | null)?.closest?.('.pt-stack .pt-card')) { ptrStart = null; return; }
    ptrStart = { id: ev.pointerId, x: ev.clientX, y: ev.clientY };
  }, { passive: true });

  stage.addEventListener('pointerup', (ev: PointerEvent) => {
    if (!ptrStart || ev.pointerId !== ptrStart.id) return;
    const dx = ev.clientX - ptrStart.x;
    const dy = ev.clientY - ptrStart.y;
    ptrStart = null;
    if (Math.abs(dx) >= 48 && Math.abs(dx) > Math.abs(dy) * 1.3) onMove(dx < 0 ? 1 : -1);
  }, { passive: true });
  stage.addEventListener('pointercancel', () => { ptrStart = null; }, { passive: true });
}

export function hasCardDraft(): boolean {
  const card = $('#view-pourtoi .pt-stack .pt-card.above');
  if (!card) return false;
  const fields = ([...card.querySelectorAll('textarea, input[type="text"], input[type="checkbox"]')] as HTMLInputElement[]);
  return fields.some((f) => (f.type === 'checkbox' ? f.checked : !!(f.value && f.value.trim())) || f === document.activeElement);
}

export function applyNavEnter(card: HTMLElement, navDir: -1 | 0 | 1) {
  if (!navDir) return;
  const cls = navDir < 0 ? 'p2-enter-left' : 'p2-enter-right';
  card.classList.remove('p2-enter-left', 'p2-enter-right');
  card.classList.add(cls);
  card.addEventListener('animationend', () => card.classList.remove(cls), { once: true });
}

export function syncPastSlot(stage: HTMLElement, zone: HTMLElement, row: Row, payload: ReturnType<typeof import('./for-you-frieze-pure.ts').selectedPastPayload>) {
  const shown = $('.pt-fr-past', stage);
  const sig = payload ? JSON.stringify(payload) : '';
  const same = shown && payload && shown.dataset.key === row.key && shown.dataset.sig === sig;
  if (shown && !same) shown.remove();
  if (!payload || same) return;
  const card = pastCard(payload);
  card.dataset.key = row.key;
  card.dataset.sig = sig;
  zone.before(card);
}

export function syncOutsideFilter(host: HTMLElement | null, row: Row | undefined, project: string | null) {
  for (const old of document.querySelectorAll('#view-pourtoi .pt-fr-outside')) old.remove();
  if (!host || !row || !project || row.kind === 'system' || row.kind === 'permission'
    || row.project === project || row.projects?.includes(project)) return;
  const line = h('p', { class: 'pt-fr-outside', role: 'status', text: tp('frise.outside_filter') });
  const textBox = $('.pt-oc-text', host);
  if (textBox) textBox.prepend(line);
  else host.prepend(line);
}

export function syncFailureBanner(stage: HTMLElement | null, failed: Parameters<typeof errorBox>[0] | null, onRetry: () => void) {
  const layout = stage?.parentElement?.parentElement;
  if (!layout) return;
  const old = $('.pt-fr-failed', layout);
  if (old) old.remove();
  if (!failed) return;
  stage?.before(h('div', { class: 'pt-fr-failed', role: 'status' },
    h('b', { text: tp('frise.history_failed') }), errorBox(failed),
    h('button', { class: 'btn small', type: 'button', text: tp('frise.retry'), onclick: onRetry })));
}

export function buildSystemRows(rawData: Record<string, any> | null, views: import('./for-you-system-pure.ts').SystemView[]): Row[] {
  const data = (rawData || {} as Record<string, any>);
  const out: Row[] = systemCardRows(views.filter((v) => !ptState.sysSettled.has(v.key)));
  for (const d of plainDecks(data)) {
    const projects = Array.isArray(d.context_projects) ? d.context_projects.filter(Boolean) : [];
    out.push({ key: `doc-${d.id}`, kind: 'system', rid: null, title: d.title, author: d.thread_subject, subject: '', at: '',
      target: `[data-doc="${d.id}"]`, deck: true, project: d.project_name || projects[0] || '', projects, color: projectColor(d.color_slot, d.color_hex) });
  }
  return out;
}
