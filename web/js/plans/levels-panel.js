/*
 * Odea v2 — levels-panel.js:
 * The redesigned "Intelligence levels" floating popover opened from the header quota ribbon
 * (`plans.js`): scannable 5-level resting view (1st try + honest status + immediate fallback
 * + excluded count pill) and in-place progressive disclosure revealing the full server-ordered
 * arbitration cascade (`1..N` eligible chain + structured excluded reasons).
 *
 * Pure view-model logic lives in `levels-cascade-pure.js`; styles live in `css/levels-panel.css`.
 * Native ES module, zero bundler, DOM-node construction only, zero emojis.
 */

import { appendAll, clear, h } from '../core/core.js';
import { tn, tp } from '../i18n/i18n-pure.js';
import { toolIcon } from '../machines/tool-icons.js';
import { buildLevelsCascade } from './levels-cascade-pure.js';
import { nextProjectKind, PROJECT_KINDS } from './levels-panel-pure.js';
import { renderNewerModels } from './levels-panel-newer.js';

/** @typedef {import('./levels-panel-pure.js').ProjectKind} ProjectKind */
/** @typedef {import('./levels-cascade-pure.js').CascadeCandidate} CascadeCandidate */
/** @typedef {import('./levels-cascade-pure.js').CascadeLevel} CascadeLevel */

const SVG_NS = 'http://www.w3.org/2000/svg';

/** @type {number | null} */
let expandedRank = null;
/** @type {WeakMap<HTMLElement, () => void>} */
const redrawByPop = new WeakMap();
/**
 * The kind of the switch that keeps the focus while its answer loads: the redraws of the
 * popover replace its nodes, so the focus goes back to that kind's button.
 * @type {string | null}
 */
let pendingKindFocus = null;

/** Resets any expanded level card and the kind focus when the levels popover closes. */
export function resetLevelsExpansion() {
  expandedRank = null;
  pendingKindFocus = null;
}

/** The label key of each kind of project of the switch. */
const KIND_LABEL_KEY = {
  none: 'levels.kind_none',
  open: 'levels.kind_open',
  no_supervised: 'levels.kind_no_supervised',
  client_zdr: 'levels.kind_zdr',
};

/**
 * The switch of the kinds of project (a radio group with roving focus: arrows, Home and End).
 * Choosing a kind collapses the expanded card and asks the host for that kind's answer.
 * @param {ProjectKind} current
 * @param {(kind: ProjectKind) => void} onKind
 */
function renderKindSwitch(current, onKind) {
  /** @param {ProjectKind} kind */
  const choose = (kind) => {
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
      onclick: (/** @type {Event} */ ev) => { ev.stopPropagation(); if (!on) choose(kind); },
      onkeydown: (/** @type {KeyboardEvent} */ ev) => {
        const next = nextProjectKind(current, ev.key);
        if (!next) return;
        ev.preventDefault();
        choose(next);
      },
    });
  }));
}

/**
 * Collapses the currently expanded level card on Escape, keeping the popover open.
 * Returns true when an expanded card was collapsed.
 * @param {HTMLElement | null} pop
 * @returns {boolean}
 */
export function collapseLevelsExpansion(pop) {
  if (expandedRank == null || !pop) return false;
  const prevRank = expandedRank;
  expandedRank = null;
  const redraw = redrawByPop.get(pop);
  if (redraw) redraw();
  /** @type {HTMLElement | null} */ (pop.querySelector(`[data-level-rank="${prevRank}"]`))?.focus({ preventScroll: true });
  return true;
}

/**
 * @param {number} size
 * @param {Array.<[string, Record<string, string>]>} paths
 * @returns {SVGSVGElement}
 */
function makeSvg(size, paths) {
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

/**
 * @param {CascadeLevel} item
 * @returns {HTMLElement}
 */
function renderFallbackLine(item) {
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

/**
 * @param {CascadeLevel} item
 * @param {(rank: number) => void} onExpand
 * @returns {HTMLElement}
 */
function renderRestingCard(item, onExpand) {
  const p = item.primary;
  const meta = item.primaryMeta;
  const tagNodes = item.isMax ? [lockSvg(), h('span', { text: meta.tierTag })] : [meta.tierTag];

  return h('button', {
    class: `lv-card${item.isMax ? ' is-max' : ''}${item.warn ? ' is-warn' : ''}`,
    type: 'button',
    dataset: { levelRank: String(item.rank) },
    'aria-expanded': 'false',
    onclick: (/** @type {Event} */ ev) => { ev.stopPropagation(); onExpand(item.rank); },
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
        h('span', { class: `lv-status is-${meta.statusTone}`, text: meta.statusText }))),
    h('span', { class: 'lv-right' },
      h('span', { class: `lv-tier-tag is-${meta.tierTone}` }, tagNodes))),
  h('span', { class: 'lv-row-sub' },
    renderFallbackLine(item),
    item.summaryPill
      ? h('span', { class: `lv-more-pill${item.hasWarnExcluded ? ' has-warn' : ''}`, text: `${item.summaryPill} ▾` })
      : h('span', { class: 'lv-more-pill', text: '▾' })));
}

/**
 * @param {CascadeLevel} item
 * @param {(rank: number) => void} onExpand
 * @returns {HTMLElement}
 */
function renderMiniRow(item, onExpand) {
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
    onclick: (/** @type {Event} */ ev) => { ev.stopPropagation(); onExpand(item.rank); },
  },
  h('span', { class: 'lv-tier-name' },
    h('i', { class: `lv-dot cs-${item.dotSlot}` }),
    h('span', { text: item.label })),
  h('span', { class: 'lv-mini-mid' },
    h('b', { text: p ? p.model : '—' }),
    sub ? h('small', { class: item.isMax ? 'is-max' : null, text: sub }) : null),
  h('span', { class: 'lv-mini-r', text: count > 0 ? `+${count} ▾` : '▾' }));
}

/**
 * @param {CascadeCandidate} c
 * @returns {HTMLElement}
 */
function renderCandidateMeter(c) {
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

/**
 * @param {CascadeCandidate} c
 * @param {boolean} excluded
 * @returns {HTMLElement}
 */
function renderCandidateRow(c, excluded) {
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
        h('span', { class: `lv-tchip ${tierCls}`.trim(), text: c.tierLabel }))),
    renderCandidateMeter(c),
    h('div', { class: 'lv-cand-why' },
      c.why.badge ? h('span', { class: `lv-cbadge is-${c.why.badgeTone}`, text: c.why.badge }) : null,
      h('span', { class: 'lv-cwhy-txt', text: c.why.detail })));
}

/**
 * @param {CascadeLevel} item
 * @param {() => void} onCollapse
 * @returns {HTMLElement}
 */
function renderExpandedCard(item, onCollapse) {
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
      onclick: (/** @type {Event} */ ev) => { ev.stopPropagation(); onCollapse(); },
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

/**
 * Renders the "Intelligence levels" popover anchored from the header ribbon (`plans.js`).
 * `quotaAccounts` is optional (used as graceful fallback for `usage_24h` / `retry_at` when
 * backend additive fields are absent).
 * `view` must be the answer for `kind` (the host passes null while that kind loads): a view of
 * another kind is never shown under the title of this one. `onKind` receives the kind the
 * switch chooses; left out, the switch is not drawn.
 * @param {import('./levels-cascade-pure.js').LevelsView|null} view
 * @param {Map<string|number, string>|null} names
 * @param {(() => void)|null} onClose
 * @param {boolean} failed
 * @param {import('./account-quota-pure.js').SubscriptionAccount[]} [quotaAccounts]
 * @param {ProjectKind} [kind] the kind of project the view answers, "none" by default
 * @param {(kind: ProjectKind) => void} [onKind]
 * @param {() => unknown} [onChanged] reads the panel again after a newer model was taken or turned down
 * @returns {HTMLElement}
 */
export function renderLevelsPanel(view, names, onClose, failed, quotaAccounts = [], kind = 'none', onKind, onChanged = () => {}) {
  const handleClose = () => {
    expandedRank = null;
    if (onClose) onClose();
  };

  const pop = h('div', {
    class: 'pl-pop pl-levels-pop',
    role: 'dialog',
    'aria-label': tp('forfaits.levels_aria'),
  });
  // The kind focus is kept until this kind's answer is drawn (or its read failed).
  const focusKind = pendingKindFocus;
  if (view || failed) pendingKindFocus = null;

  const drawBody = () => {
    const items = view ? buildLevelsCascade(view, names, quotaAccounts) : null;
    const expanded = items && expandedRank != null ? items.find((i) => i.rank === expandedRank) : null;
    if (!expanded) expandedRank = null;

    const onExpand = (/** @type {number} */ rank) => { expandedRank = rank; drawBody(); };
    const onCollapse = () => { expandedRank = null; drawBody(); };

    // appendAll skips an absent child (the native append would write the word "null").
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
    // The host appends the popover after this call: the focus waits for the next frame.
    requestAnimationFrame(() => {
      /** @type {HTMLElement | null} */ (pop.querySelector(`[data-level-kind="${focusKind}"]`))?.focus({ preventScroll: true });
    });
  }
  return pop;
}
