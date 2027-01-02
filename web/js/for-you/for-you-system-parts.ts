import { clear, copyText, h } from '../core/core.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { gauge } from '../participants/participants.ts';
import { formatDiffValue, formatPreflightField } from '../projects/repositories-pure.ts';
import { invitationMessage } from '../threads/gateway-pure.ts';
import { formatShortDateTime } from '../core/formats-pure.ts';
import { removalPreviewNode } from '../structures/structure-removal.ts';
import { gatewayProposalView } from './for-you-sections-pure.ts';
import { isFirstValidation, plansMissing, requestRows, structureOverview } from './for-you-structure-request-pure.ts';
import type { OverviewSeat, StructureRequestCard } from './for-you-structure-request-pure.ts';

export type SystemView = import('./for-you-system-pure.ts').SystemView;

const MAX_SEAT_DEPTH = 5;

function overviewPair(label: string, value: Node | string): [HTMLElement, HTMLElement] {
  return [h('dt', { text: label }), h('dd', {}, value)];
}

function overviewSeatNode(seat: OverviewSeat): HTMLElement {
  const meta = [seat.levels, ...seat.limits].filter(Boolean).join(' · ');
  const item = h('li', { class: 'pt-structure-seat', dataset: { depth: String(seat.depth) } },
    h('span', { class: 'pt-structure-seat-name', text: seat.name }),
    meta ? h('span', { class: 'pt-structure-seat-meta', text: meta }) : null);
  if (seat.depth > 0) item.style?.setProperty('--seat-depth', String(Math.min(seat.depth, MAX_SEAT_DEPTH)));
  return item;
}

function overviewNamesNode(names: readonly string[]): HTMLElement {
  return h('ul', { class: 'pt-structure-names' }, ...names.map((name) => h('li', { text: name })));
}

function overviewNode(card: StructureRequestCard): Node | null {
  if (!isFirstValidation(card)) return null;
  const overview = structureOverview(card);
  if (!overview) {
    return card.plans && plansMissing(card)
      ? h('p', { class: 'pt-structure-missing', text: tp('structures.req_unread') })
      : null;
  }
  const items: HTMLElement[] = [];
  if (overview.purpose) items.push(...overviewPair(tp('structures.goal'), overview.purpose));
  items.push(...overviewPair(tp('structures.req_overview_agents'), overview.maxAgents));
  if (overview.seats.length) {
    items.push(...overviewPair(
      tp('structures.req_overview_seats'),
      h('ul', { class: 'pt-structure-seats' }, ...overview.seats.map(overviewSeatNode)),
    ));
  }
  if (overview.threads.length) items.push(...overviewPair(tp('structures.req_overview_threads'), overviewNamesNode(overview.threads)));
  if (overview.templates.length) items.push(...overviewPair(tp('structures.temporary_threads_title'), overviewNamesNode(overview.templates)));
  return h('dl', { class: 'pt-structure-overview' }, ...items);
}

function changeDetail(card: StructureRequestCard): Node | null {
  const rows = requestRows(card);
  if (!rows.length) return null;
  const table = h('table', { class: 'pt-structure-table' },
    h('thead', {}, h('tr', {}, ...['what', 'before', 'after'].map((column) => h('th', { text: tp(`structures.req_column_${column}`) })))),
    h('tbody', {}, ...rows.map((row) => h('tr', {},
      h('td', { text: row.label }), h('td', { text: row.before }), h('td', { text: row.after })))));
  return h('details', { class: 'pt-sys-details' }, h('summary', { text: tp('structures.req_detail') }),
    card.plans && plansMissing(card) ? h('p', { class: 'pt-structure-missing', text: tp('structures.req_unread') }) : null, table);
}

function changeNodes(card: StructureRequestCard): Node {
  return h('div', { class: 'pt-structure' },
    h('p', { class: 'pt-structure-why' }, h('b', { text: tp('structures.req_why') }), h('span', { text: card.reason })),
    overviewNode(card),
    card.gesture === 'remove' && card.removal_preview ? removalPreviewNode(card.removal_preview) : null,
    changeDetail(card));
}

function extraNodes(view: SystemView): Node | null {
  const item = view.item;
  if (view.kind === 'structure') return changeNodes(item);
  if (view.kind === 'compaction' && item.metrics && item.metrics.context_used != null) {
    return h('p', { class: 'pt-sys-context' }, `${tp('sys.context')} `, gauge(item.metrics));
  }
  if (view.kind === 'alert' && item.diff?.length) {
    const empty = tp('pt.project_alert_empty');
    return h('ul', { class: 'pt-alert-diff' }, ...item.diff.map((d: any) => h('li', {},
      h('code', { text: formatPreflightField(d.field, tp) }), ': ',
      h('span', { class: 'pt-diff-before', text: formatDiffValue(d.before, empty) }), ' → ',
      h('span', { class: 'pt-diff-after', text: formatDiffValue(d.after, empty) }))));
  }
  return null;
}

const contents = new WeakMap<HTMLElement, HTMLElement[]>();

export function contentNodes(view: SystemView): HTMLElement[] {
  const extra = extraNodes(view) as HTMLElement | null;
  return [...view.lines.map((text) => h('p', { text }) as HTMLElement), ...(extra ? [extra] : [])];
}

export function keepContent(card: HTMLElement, nodes: HTMLElement[]) {
  contents.set(card, nodes);
}

export function completeContent(card: HTMLElement, view: SystemView, onResize: () => void) {
  const former = contents.get(card);
  if (!former?.length) return;
  const nodes = contentNodes(view);
  const detailsIn = (list: HTMLElement[]) => list.map((node) => node.querySelector?.('.pt-sys-details') as HTMLDetailsElement | null).find(Boolean);
  const details = detailsIn(nodes);
  if (details) {
    if (detailsIn(former)?.open) details.open = true;
    details.addEventListener('toggle', onResize);
  }
  former[0].before(...nodes);
  for (const node of former) node.remove();
  contents.set(card, nodes);
  const title = card.querySelector('.pt-ctitle');
  if (title) title.textContent = view.title;
  card.setAttribute('aria-label', view.title);
  if (card.dataset.height) card.dataset.frozen = card.dataset.height;
  for (const box of card.querySelectorAll('.pt-cbody, .pt-oc-text') as NodeListOf<HTMLElement>) (box.onscroll as (() => void) | null)?.();
}

const whenAt = (iso: string|null|undefined) => { try { return formatShortDateTime(new Date(iso || '')); } catch (e) { return iso || ''; } };

/** The approved gateway keeps its link and code on the card until "Done". */
export function gatewayResult(card: HTMLElement, view: SystemView, answer: any, done: () => void) {
  const v = gatewayProposalView(view.item);
  const gw = answer?.gateway || {};
  const revoked = v.action === 'extend' || v.action === 'revoke';
  const text = revoked ? '' : invitationMessage(gw, whenAt);
  const nodes = [h('b', { text: v.approvedTitle })];
  if (revoked && !text) {
    nodes.push(h('p', { text: tp(v.action === 'revoke' ? 'pt.gw_prop_revoked_hint' : 'pt.gw_prop_extended_hint') }));
  } else {
    const copy = h('button', { class: 'btn', type: 'button', text: tp('pt.gw_prop_copy') });
    copy.onclick = async () => {
      const ok = await copyText(text);
      copy.textContent = ok ? tp('pt.gw_prop_copied') : tp('pt.gw_prop_copy_denied');
    };
    nodes.push(h('p', { text: tp('pt.gw_prop_share_hint') }));
    if (gw.link) nodes.push(h('div', { class: 'pt-gwp-field' }, h('span', { class: 'pt-gwp-label', text: tp('pt.gw_prop_link') }), h('code', { text: gw.link })));
    if (gw.code) nodes.push(h('div', { class: 'pt-gwp-field' }, h('span', { class: 'pt-gwp-label', text: tp('pt.gw_prop_code') }), h('code', { text: gw.code })));
    nodes.push(copy);
  }
  const finish = h('button', { class: 'btn primary', type: 'button', text: tp('sys.done'), onclick: done });
  const side = (card.querySelector('.pt-free') || card as HTMLElement);
  if (card.dataset.height) card.dataset.frozen = card.dataset.height;
  card.querySelector('.pt-copts')?.remove();
  (card.querySelector('.pt-oc-text .pt-cbody') || card.querySelector('.pt-cbody') || side)
    .appendChild(h('div', { class: 'pt-gwp-result' }, nodes));
  clear(side).append(finish);
}
