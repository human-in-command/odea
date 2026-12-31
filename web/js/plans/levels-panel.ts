
import { appendAll, clear, h } from '../core/core.ts';
import { unreadSentence } from '../core/unread-pure.ts';
import { tn, tp } from '../i18n/i18n-pure.ts';
import { toolIcon } from '../machines/tool-icons.ts';
import { buildLevelsCascade } from './levels-cascade-pure.ts';
import { nextProjectKind, PROJECT_KINDS } from './levels-panel-pure.ts';
import { renderNewerModels } from './levels-panel-newer.ts';

export type ProjectKind = import('./levels-panel-pure.ts').ProjectKind;
export type CascadeCandidate = import('./levels-cascade-pure.ts').CascadeCandidate;
export type CascadeLevel = import('./levels-cascade-pure.ts').CascadeLevel;

const SVG_NS = 'http://www.w3.org/2000/svg';

let expandedRank: number | null = null;
const redrawByPop: WeakMap<HTMLElement, () => void> = new WeakMap();
/** Redraws replace popover nodes, so keep pending kind to restore focus after load. */
let pendingKindFocus: string | null = null;

export function resetLevelsExpansion() {
  expandedRank = null;
  pendingKindFocus = null;
}

const KIND_LABEL_KEY = {
  none: 'levels.kind_none',
  open: 'levels.kind_open',
  no_supervised: 'levels.kind_no_supervised',
  client_zdr: 'levels.kind_zdr',
};

function renderKindSwitch(current: ProjectKind, onKind: (kind: ProjectKind) => void) {
  const choose = (kind: ProjectKind) => {
    expandedRank = null;
    pendingKindFocus = kind;
    onKind(kind);
  };
  return h('div', {
    class: 'lv-kinds',
    role: 'radiogroup',
    'aria-label': tp('levels.kind_aria'),
  }, PROJECT_KINDS.map((kind) => {
    const on = kind === current;
    return h('button', {
      class: `lv-kind${on ? ' is-on' : ''}`,
      type: 'button',
      role: 'radio',
      'aria-checked': on ? 'true' : 'false',
      tabindex: on ? '0' : '-1',
      dataset: { levelKind: kind },
      text: tp(KIND_LABEL_KEY[kind]),
      onclick: (ev: Event) => { ev.stopPropagation(); if (!on) choose(kind); },
      onkeydown: (ev: KeyboardEvent) => {
        const next = nextProjectKind(current, ev.key);
        if (!next) return;
        ev.preventDefault();
        choose(next);
      },
    });
  }));
}

export function collapseLevelsExpansion(pop: HTMLElement | null): boolean {
  if (expandedRank == null || !pop) return false;
  const prevRank = expandedRank;
  expandedRank = null;
  const redraw = redrawByPop.get(pop);
  if (redraw) redraw();
  ((pop.querySelector(`[data-level-rank="${prevRank}"]`)) as HTMLElement | null)?.focus({ preventScroll: true });
  return true;
}

function makeSvg(size: number, paths: Array<[string, Record<string, string>]>): SVGSVGElement {
  const svg = document.createElementNS(SVG_NS, 'svg');
  svg.setAttribute('viewBox', '0 0 16 16');
  svg.setAttribute('width', String(size));
  svg.setAttribute('height', String(size));
  svg.setAttribute('fill', 'none');
  svg.setAttribute('stroke', 'currentColor');
  svg.setAttribute('stroke-width', '1.5');
  svg.setAttribute('stroke-linecap', 'round');
  svg.setAttribute('stroke-linejoin', 'round');
  svg.setAttribute('aria-hidden', 'true');
  svg.setAttribute('class', 'lv-svg');
  for (const [tag, attrs] of paths) {
    const node = document.createElementNS(SVG_NS, tag);
    for (const [k, v] of Object.entries(attrs)) node.setAttribute(k, v);
    svg.appendChild(node);
  }
  return svg;
}

const lockSvg = () => makeSvg(11, [
  ['rect', { x: '3', y: '7', width: '10', height: '7', rx: '1.5' }],
  ['path', { d: 'M5.5 7V5a2.5 2.5 0 0 1 5 0v2' }],
]);

const infoSvg = () => makeSvg(14, [
  ['circle', { cx: '8', cy: '8', r: '6.2' }],
  ['path', { d: 'M8 7.2v3.6M8 4.8v.4' }],
]);

function renderFallbackLine(item: CascadeLevel): HTMLElement {
  if (item.isMax) {
    const firstExcl = item.excluded[0];
    const msg = firstExcl
      ? `${firstExcl.accountTitle} ${firstExcl.model} (${(firstExcl.why.badge ?? '').toLowerCase()}) · ${tp('levels.max_no_auto')}`
      : tp('levels.max_no_auto');
    return h('span', { class: 'lv-fallback' }, h('small', { text: msg }));
  }
  if (!item.runners.length) {
    return h('span', { class: 'lv-fallback' }, h('small', { text: tp('levels.no_fallback') }));
  }
  const r = item.runners[0];
  const meta = [r.accountTitle, r.pctText || (r.unmeasuredFree ? r.tierLabel : null)].filter(Boolean).join(' · ');
  return h('span', { class: 'lv-fallback' },
    h('span', { class: 'lv-arrow', text: tp('levels.then_prefix') }),
    ' ',
    h('b', { text: r.model }),
    meta ? ' ' : null,
    meta ? h('small', { text: `(${meta})` }) : null);
}

function renderRestingCard(item: CascadeLevel, onExpand: (rank: number) => void): HTMLElement {
  const p = item.primary;
  const meta = item.primaryMeta;
  const tagNodes = item.isMax ? [lockSvg(), h('span', { text: meta.tierTag })] : [meta.tierTag];

  return h('button', {
    class: `lv-card${item.isMax ? ' is-max' : ''}${item.warn ? ' is-warn' : ''}`,
    type: 'button',
    dataset: { levelRank: String(item.rank) },
    'aria-expanded': 'false',
    onclick: (ev: Event) => { ev.stopPropagation(); onExpand(item.rank); },
  },
  h('span', { class: 'lv-row-main' },
    h('span', { class: 'lv-tier' },
      h('span', { class: 'lv-tier-name' },
        h('i', { class: `lv-dot cs-${item.dotSlot}` }),
        h('span', { text: item.label })),
      h('span', { class: 'lv-tier-sub', text: item.subtitle })),
    h('span', { class: 'lv-primary' },
      h('span', { class: `lv-ic-box${item.isMax ? ' is-max' : ''}` }, toolIcon(p ? p.iconKey : '')),
      h('span', { class: 'lv-prim-txt' },
        h('span', { class: 'lv-prim-top' },
          h('b', { class: 'lv-model', text: p ? p.model : '—' }),
          p ? h('span', { class: 'lv-prov', text: p.pairLabel }) : null),
        meta.statusText ? h('span', { class: `lv-status is-${meta.statusTone}`, text: meta.statusText }) : null)),
    h('span', { class: 'lv-right' },
      h('span', { class: `lv-tier-tag is-${meta.tierTone}` }, tagNodes))),
  h('span', { class: 'lv-row-sub' },
    renderFallbackLine(item),
    item.summaryPill
      ? h('span', { class: `lv-more-pill${item.hasWarnExcluded ? ' has-warn' : ''}`, text: `${item.summaryPill} ▾` })
      : h('span', { class: 'lv-more-pill', text: '▾' })));
}

function renderMiniRow(item: CascadeLevel, onExpand: (rank: number) => void): HTMLElement {
  const p = item.primary;
  const next = item.runners[0];
  const sub = item.isMax
    ? tp('levels.status_max_approval')
    : [
      p ? p.accountTitle : null,
      p && p.pctText ? p.pctText : null,
      next ? `${tp('levels.then_prefix')} ${next.model}${next.pctText ? ` (${next.pctText})` : ''}` : null,
    ].filter(Boolean).join(' · ');
  const count = Math.max(0, item.totalCount - 1);

  return h('button', {
    class: `lv-mini${item.isMax ? ' is-max' : ''}`,
    type: 'button',
    dataset: { levelRank: String(item.rank) },
    'aria-expanded': 'false',
    onclick: (ev: Event) => { ev.stopPropagation(); onExpand(item.rank); },
  },
  h('span', { class: 'lv-tier-name' },
    h('i', { class: `lv-dot cs-${item.dotSlot}` }),
    h('span', { text: item.label })),
  h('span', { class: 'lv-mini-mid' },
    h('b', { text: p ? p.model : '—' }),
    sub ? h('small', { class: item.isMax ? 'is-max' : null, text: sub }) : null),
  h('span', { class: 'lv-mini-r', text: count > 0 ? `+${count} ▾` : '▾' }));
}

function renderCandidateMeter(c: CascadeCandidate): HTMLElement {
  if (c.filling != null) {
    const barCls = c.saturated || c.filling >= 95 ? 'is-bad' : (c.filling >= 80 ? 'is-warn' : '');
    return h('div', { class: 'lv-cand-meter' },
      h('div', { class: 'lv-cand-mtop' },
        h('span', { class: barCls || null, text: c.pctText }),
        c.paceText ? h('small', { text: `pace ${c.paceText}` }) : null),
      h('span', { class: 'lv-cand-bar' },
        h('i', { class: barCls || null, style: `width:${Math.min(100, Math.max(2, c.filling))}%` })));
  }
  if (c.unmeasuredFree && c.usage24hTokens) {
    return h('div', { class: 'lv-cand-meter' },
      h('div', { class: 'lv-cand-mtop' },
        h('span', { class: 'is-live', text: c.usage24hTokens }),
        h('small', { text: '24 h' })),
      h('span', { class: 'lv-cand-bar' }, h('i', { class: 'is-live', style: 'width:38%' })));
  }
  if (c.retryAttempt > 0) {
    return h('div', { class: 'lv-cand-meter' },
      h('div', { class: 'lv-cand-mtop' }, h('small', { text: `#${c.retryAttempt}` })));
  }
  return h('div', { class: 'lv-cand-meter' },
    h('div', { class: 'lv-cand-mtop' }, h('small', { text: '—' })));
}

function renderCandidateRow(c: CascadeCandidate, excluded: boolean): HTMLElement {
  const isFirst = !excluded && c.step === 1;
  const extraCount = (c.extraModels || []).length;
  const tierCls = c.billingTier === 'free' ? 'is-free' : (c.billingTier === 'local' ? 'is-local' : '');

  return h('div', { class: `lv-cand${isFirst ? ' is-first' : ''}${excluded ? ' is-excluded' : ''}` },
    h('span', { class: 'lv-cand-step', text: excluded ? '–' : String(c.step) }),
    h('span', { class: 'lv-cand-ic' }, toolIcon(c.iconKey)),
    h('div', { class: 'lv-cand-id' },
      h('div', { class: 'lv-cand-model-row' },
        h('b', { text: c.model }),
        extraCount > 0 ? h('span', {
          class: 'lv-extra-chip',
          title: c.extraModels.join(', '),
          text: tn('levels.extra_models', extraCount),
        }) : null),
      h('small', null,
        h('span', { text: c.pairLabel }),
        h('span', { class: `lv-tchip ${tierCls}`.trim(), text: c.tierLabel }),
        c.quotaKey ? h('span', { class: 'lv-tchip', text: c.quotaText }) : null)),
    renderCandidateMeter(c),
    h('div', { class: 'lv-cand-why' },
      c.why.badge ? h('span', { class: `lv-cbadge is-${c.why.badgeTone}`, text: c.why.badge }) : null,
      h('span', { class: 'lv-cwhy-txt', text: c.why.detail })));
}

function renderExpandedCard(item: CascadeLevel, onCollapse: () => void): HTMLElement {
  return h('article', {
    class: `lv-open${item.isMax ? ' is-max' : ''}`,
    dataset: { levelExpanded: String(item.rank) },
  },
  h('div', { class: 'lv-open-head' },
    h('div', { class: 'lv-open-hl' },
      h('div', { class: 'lv-open-title' },
        h('i', { class: `lv-dot cs-${item.dotSlot}` }),
        h('b', { text: item.label }),
        h('span', {
          class: 'lv-count-pill',
          text: tp('levels.expanded_badge', { elig: item.active.length, excl: item.excluded.length }),
        })),
      h('span', { class: 'lv-open-help', text: item.help })),
    h('button', {
      class: 'lv-fold-pill',
      type: 'button',
      dataset: { levelCollapse: String(item.rank) },
      'aria-expanded': 'true',
      onclick: (ev: Event) => { ev.stopPropagation(); onCollapse(); },
      text: `${tp('levels.fold_btn')} ▴`,
    })),
  h('div', { class: 'lv-cascade' },
    h('div', { class: 'lv-sec-lbl' },
      h('span', { text: tp('levels.sec_active') }),
      h('span', { text: tp('levels.sec_active_r') })),
    item.active.length
      ? h('div', { class: 'lv-cand-list' }, item.active.map((c) => renderCandidateRow(c, false)))
      : h('p', { class: 'lv-empty', text: tp('levels.none') }),
    item.excluded.length ? [
      h('div', { class: 'lv-sec-lbl' },
        h('span', { text: tp('levels.sec_excluded', { niveau: item.label, n: item.excluded.length }) }),
        h('span', { text: tp('levels.sec_excluded_r') })),
      h('div', { class: 'lv-cand-list' }, item.excluded.map((c) => renderCandidateRow(c, true))),
    ] : null));
}

/** Host passes view=null while kind loads so another kind's view never shows under this title. */
export function renderLevelsPanel(view: import('./levels-cascade-pure.ts').LevelsView|null, names: Map<string|number, string>|null, onClose: (() => void)|null, failed: boolean, quotaAccounts: import('./account-quota-pure.ts').SubscriptionAccount[] = [], kind: ProjectKind = 'none', onKind?: (kind: ProjectKind) => void, onChanged: () => unknown = () => {}): HTMLElement {
  const handleClose = () => {
    expandedRank = null;
    if (onClose) onClose();
  };

  const pop = h('div', {
    class: 'pl-pop pl-levels-pop',
    role: 'dialog',
    'aria-label': tp('forfaits.levels_aria'),
  });
  const focusKind = pendingKindFocus;
  if (view || failed) pendingKindFocus = null;

  const drawBody = () => {
    const items = view ? buildLevelsCascade(view, names, quotaAccounts) : null;
    const expanded = items && expandedRank != null ? items.find((i) => i.rank === expandedRank) : null;
    if (!expanded) expandedRank = null;

    const onExpand = (rank: number) => { expandedRank = rank; drawBody(); };
    const onCollapse = () => { expandedRank = null; drawBody(); };
    const unreadNote = unreadSentence(view?.unread);

    // appendAll skips null children (native append writes the word "null").
    appendAll(clear(pop), [
      h('div', { class: 'lv-pop-head' },
        h('div', { class: 'lv-pop-hl' },
          h('div', { class: 'lv-pop-htop' },
            h('b', { text: tp('forfaits.levels_title') }),
            h('span', {
              class: 'lv-count-pill',
              text: expanded ? expanded.label : tp('levels.count_badge', { n: 5 }),
            })),
          h('span', {
            class: 'lv-pop-sub',
            text: tp(expanded ? 'levels.order_sub_open' : 'levels.order_sub'),
          })),
        h('button', {
          class: 'pl-pop-close',
          type: 'button',
          'aria-label': tp('forfaits.close'),
          text: '✕',
          onclick: handleClose,
        })),
      onKind ? renderKindSwitch(kind, onKind) : null,
      unreadNote ? h('div', { class: 'error-line', role: 'status', text: unreadNote }) : null,
      !items
        ? h('p', { class: 'lv-empty', text: tp(failed ? 'levels.failed' : 'levels.loading') })
        : h('div', { class: 'lv-list' }, items.map((item) => {
          let card;
          if (expanded && item.rank === expanded.rank) card = renderExpandedCard(item, onCollapse);
          else if (expanded) card = renderMiniRow(item, onExpand);
          else card = renderRestingCard(item, onExpand);
          return [card, ...renderNewerModels(view, item.rank, names, onChanged)];
        })),
      h('div', { class: 'lv-pop-foot' },
        h('div', { class: 'lv-honest' }, infoSvg(), h('span', { text: tp('levels.honest_note') })),
        h('a', { class: 'lv-set-btn', href: '/subscriptions', onclick: handleClose, text: tp('levels.set_link') })),
    ]);
  };

  redrawByPop.set(pop, drawBody);
  drawBody();
  if (focusKind) {
    // Host appends the popover after this call; focus waits for the next frame.
    requestAnimationFrame(() => {
      ((pop.querySelector(`[data-level-kind="${focusKind}"]`)) as HTMLElement | null)?.focus({ preventScroll: true });
    });
  }
  return pop;
}
