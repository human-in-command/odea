/*
 * Odea v2 — the user's interface, plans-popover.js:
 * the one floating detail popover (#911) opened from every ribbon card or collapsed chip,
 * whatever the account kind: its state and when it comes back, its 24 h / 7 d volumes,
 * the 7-day curve (credit burn, daily requests, or plain consumption), the primary/secondary
 * scope groups of the provider's own meter when it has one, recent burn pills, server
 * forecasts, and viewport-clamped positioning.
 *
 * Imports `plans-shared.js`; never imports `plans.js` or `plans-tiles.js`.
 */

import { ago, h, parse, when } from '../core/core.js';
import { scopeLabel, quotaDisplay, dayCurveHeading, levelTier, windowLengthRank } from './plan-metering.js';
import { shortDueDate } from '../participants/model-selection-pure.js';
import { tp } from '../i18n/i18n-pure.js';
import { formatTokensShort, formatPercent } from '../core/formats-pure.js';
import { compactDue, dueDate, reliabilityLabel, tagLabel } from './plans-shared.js';
import { ribbonCardModel, volumeLine } from './ribbon-card-pure.js';
import { burnPill, dayRequestsCurve, usageCurveSvg, weekCurve, weekCurveScopes } from './plans-curves.js';

/** @typedef {import('./plan-metering.js').SeriesPoint} SeriesPoint */
/** @typedef {import('../../../tests/front/types/api.js').QuotaWindow} QuotaWindow */

/** @typedef {import('./plans-model-pure.js').PopoverEntry} PopoverEntry */
/** @typedef {import('./plans-model-pure.js').QuotaGroup} QuotaGroup */

/**
 * @param {QuotaGroup} g
 * @param {'primary'|'secondary'|null} role
 * @param {PopoverEntry} item
 * @param {number} nowMs
 */
function renderPopoverGroup(g, role, item, nowMs) {
  const grp = h('div', { class: `pl-pop-group${role ? ` is-${role}` : ''}` });
  const scopeTxt = g.scope ? scopeLabel(g.scope) : (role ? tp('forfaits.scope_general_short') : '');
  if (scopeTxt || role) {
    grp.appendChild(h('div', { class: 'pl-pop-group-head' },
      scopeTxt ? h('span', { class: 'pl-pop-scope', text: scopeTxt }) : h('span'),
      role === 'primary'
        ? h('span', { class: 'pl-role-badge is-primary', text: tp('forfaits.primary_pool_tag') })
        : role === 'secondary'
          ? h('span', { class: 'pl-role-badge is-secondary', text: tp('forfaits.secondary_pool_tag') })
          : null));
  }
  /** @type {Array.<QuotaWindow & {reliability?: string|null}>} */
  const rows = [...g.quotas].sort((a, b) => windowLengthRank(b.window) - windowLengthRank(a.window));
  for (const q of rows) {
    const amount = q.unit === 'amount';
    const d = quotaDisplay(q, { style: 'compact' });
    const pct = d.pct;
    const tier = levelTier(q, item.degrade, nowMs);
    const reset = shortDueDate(q.resets_at, nowMs);
    const valText = amount ? d.main : `${q.reliability === 'assumed' ? '≈ ' : ''}${d.main}`;
    const resetTitle = q.resets_at ? `${tp('forfaits.resets_at', { quand: when(q.resets_at) })} (${dueDate(q.resets_at)})` : null;
    grp.appendChild(h('div', { class: 'pl-pop-win' },
      h('span', { class: 'pl-pop-tag', text: tagLabel(q.window) }),
      amount ? h('span') : h('span', { class: 'pl-gauge-bar', 'aria-hidden': 'true' },
        h('span', { class: `pl-gauge-fill is-${tier}`, style: `width:${Math.max(0, Math.min(100, pct ?? 0))}%` })),
      h('span', { class: `pl-pop-pct is-${tier}`, title: d.detail || null }, valText,
        d.count ? h('small', { class: 'pl-pop-count', text: d.count }) : null,
        q.measured_at ? h('small', { class: 'pl-pop-age', text: ago(q.measured_at) }) : null),
      reset ? h('span', {
        class: `pl-pop-reset${tier === 'blocked' ? ' is-blocked' : tier === 'warn' ? ' is-warn' : ''}`,
        title: resetTitle,
        text: `↻ ${reset}`,
      }) : h('span', { class: 'pl-pop-reset', text: '' })));
  }
  return grp;
}

/**
 * The one floating detail popover (#911), opened from every card and collapsed chip: the
 * state and when it comes back, the 24 h / 7 d volumes, the 7-day curve, the provider's own
 * meter when it has one, and the link to set the account up in Subscriptions.
 */
/**
 * @param {PopoverEntry} item
 * @param {number} nowMs
 * @param {(ev: Event) => void} onClose
 * @returns {HTMLElement}
 */
/**
 * The head of the sheet: its name, its state with when it comes back, and the close button.
 * @param {PopoverEntry} item
 * @param {ReturnType<typeof ribbonCardModel>} model
 * @param {number} nowMs
 * @param {() => void} onClose
 */
function popoverHead(item, model, nowMs, onClose) {
  const sub = item.fullLabel !== item.name ? item.fullLabel : (item.plan || '');
  // The state once, in the title badge, with when it comes back beside it (#911 review):
  // « Plein · ↻ 3j », « Refuse · ↻ dans 12 min ». A refusal's whole sentence stays in the
  // footer, where the sheet explains itself.
  const whenTxt = model.whenText
    || (model.whenIso ? `↻ ${compactDue(model.whenIso, nowMs) || dueDate(model.whenIso) || ''}`.trim() : null);
  return h('div', { class: 'pl-pop-head' },
    h('div', { class: 'pl-pop-title' },
      h('b', { text: item.name }),
      sub ? h('span', { class: 'pl-pop-sub', text: sub }) : null),
    item.suspended ? h('span', { class: 'pl-badge is-suspended', text: tp('forfaits.suspended_tag') })
      : item.manualOnly ? h('span', { class: 'pl-badge is-manual', text: tp('forfaits.manual_tag') }) : null,
    h('span', {
      class: `pl-badge is-${model.tone}`,
      text: whenTxt ? `${model.stateText} · ${whenTxt}` : model.stateText,
    }),
    h('button', {
      class: 'pl-pop-close', type: 'button',
      'aria-label': tp('forfaits.close'), text: '✕', onclick: onClose,
    }));
}

/**
 * The 24 h and 7 d volumes: never for an out-of-service account, and a missing figure is
 * never shown as zero (#911).
 * @param {PopoverEntry} item
 * @param {ReturnType<typeof ribbonCardModel>} model
 * @returns {HTMLElement|null}
 */
function popoverVolumes(item, model) {
  const outOfService = model.state === 'suspended' || model.state === 'unconnected'
    || model.state === 'offline';
  if (outOfService) return null;
  const vol7 = volumeLine(item.usage7d, { sessions: true });
  if (!model.volume && !vol7) return null;
  return h('div', { class: 'pl-pop-volume' },
    model.volume ? h('div', { class: 'pl-pop-vol-line' },
      h('span', { class: 'pl-pop-vol-lbl', text: tp('forfaits.vol_24h') }),
      h('span', { class: 'pl-pop-vol-val', text: model.volume })) : null,
    vol7 ? h('div', { class: 'pl-pop-vol-line' },
      h('span', { class: 'pl-pop-vol-lbl', text: tp('forfaits.vol_7d') }),
      h('span', { class: 'pl-pop-vol-val', text: vol7 })) : null);
}

/**
 * The provider's own meter: its primary group, then its secondary pools when it has any.
 * @param {PopoverEntry} item
 * @param {number} nowMs
 * @returns {HTMLElement[]}
 */
function popoverMeter(item, nowMs) {
  const nodes = [];
  const secondaryPools = Array.isArray(item.secondaryPools) ? item.secondaryPools : [];
  const hasSecondary = secondaryPools.length > 0;
  if (item.primaryGroup) {
    nodes.push(renderPopoverGroup(item.primaryGroup, hasSecondary ? 'primary' : null, item, nowMs));
  }
  if (hasSecondary) {
    const secWrap = h('div', { class: 'pl-pop-secondary' });
    for (const g of secondaryPools) {
      secWrap.appendChild(renderPopoverGroup(g, 'secondary', item, nowMs));
    }
    secWrap.appendChild(h('p', { class: 'pl-pop-sec-note', text: tp('forfaits.secondary_pool_note') }));
    nodes.push(secWrap);
  }
  return nodes;
}

/**
 * The trend: the 7-day curve (credit burn, else the daily requests, else the plain daily
 * consumption), the recent burn pills and the server forecasts. Null when there is none.
 * @param {PopoverEntry} item
 * @param {number} nowMs
 * @returns {HTMLElement|null}
 */
function popoverTrend(item, nowMs) {
  const curve = item.credit ? weekCurve(item.credit, item.period || {}) : null;
  // A multi-scope sheet stacks one curve per scope in canonical order, each on its own
  // vertical scale with its own peak; the global header omits a misleading merged peak.
  const scopesDraw = curve && item.creditScopes
    ? weekCurveScopes(item.creditScopes, { step: curve ? curve.step : undefined, days: curve ? curve.days : undefined })
    : null;
  const dayHead = !curve && item.dayRequests ? dayCurveHeading(item.dayRequests) : null;
  const dayCurve = dayHead && item.dayRequests ? dayRequestsCurve(item.dayRequests, nowMs) : null;
  const dayHeadRight = dayHead ? dayHead.right : null;
  // The 7-day curve (#911): the credit burn when the meter draws one, else the plain
  // daily consumption series of the account, when it holds two days or more.
  const usageDaily = item.usage7d && Array.isArray(item.usage7d.daily) ? item.usage7d.daily : null;
  const usageCurve = !curve && usageDaily && usageDaily.length >= 2 ? usageCurveSvg(usageDaily) : null;
  const deltas = Array.isArray(item.deltas) ? item.deltas : [];
  const forecasts = Array.isArray(item.forecasts) ? item.forecasts : [];
  if (!(curve || dayCurve || usageCurve || deltas.length || forecasts.length)) return null;

  const trend = h('div', { class: 'pl-pop-trend' });
  const headRight = curve
    ? tp('forfaits.credit_peak', { pic: formatPercent(curve.pic, 1), pas: curve.step })
    : tp('forfaits.recent_deltas');
  const tokensTip = (item.tokens7d ?? 0) > 0 ? tp('forfaits.tokens_7d_tip', { total: formatTokensShort(item.tokens7d ?? 0) }) : null;
  trend.appendChild(h('div', { class: 'pl-pop-trend-head', title: scopesDraw ? tokensTip : null },
    h('strong', { text: curve
      ? tp('forfaits.activity_days', { n: curve.days })
      : dayHead ? dayHead.title
        : usageCurve ? tp('forfaits.activity_days', { n: usageDaily ? usageDaily.length : 0 })
          : tp('forfaits.recent_deltas') }),
    curve && !scopesDraw ? h('span', { text: headRight, title: tokensTip })
      : dayHeadRight ? h('span', { text: dayHeadRight }) : null));
  if (scopesDraw) {
    trend.appendChild(h('div', {
      class: 'pl-pop-curves',
      role: 'group',
      'aria-label': tp('forfaits.week_scopes_aria', { n: scopesDraw.length }),
    },
      ...scopesDraw.map((s) => h('div', { class: 'pl-pop-scope-curve' },
        h('div', { class: 'pl-pop-scope-curve-head' },
          h('span', { class: 'fc-leg' },
            h('span', { class: `fc-leg-dot ${s.cls}`, 'aria-hidden': 'true' }),
            s.label),
          h('span', { class: 'pl-pop-scope-curve-peak', text: s.peakText })),
        h('span', { class: 'f-curve-frame' }, s.svg))),
      h('div', { class: 'pl-pop-curves-axis', 'aria-hidden': 'true' },
        h('span', { class: 'pl-pop-axis-7j', text: tp('forfaits.days_short', { n: curve ? curve.days : 0 }) }),
        h('span', { class: 'pl-pop-axis-24h', text: '24h' }))));
  } else if (curve) {
    trend.appendChild(h('div', { class: 'pl-pop-curve' },
      h('span', { class: 'f-curve-frame', 'aria-hidden': 'true' },
        curve.svg,
        h('span', { class: 'fc-rep fc-rep-7j', text: tp('forfaits.days_short', { n: curve.days }) }),
        h('span', { class: 'fc-rep fc-rep-24h', text: '24h' }))));
  }
  if (dayCurve) {
    trend.appendChild(h('div', { class: 'pl-pop-curve' },
      h('span', { class: 'f-curve-frame' },
        dayCurve,
        h('span', { class: 'fc-rep fc-rep-7j', text: '00h UTC' }),
        h('span', { class: 'fc-rep fc-rep-24h', text: tp('forfaits.now_short') }))));
  }
  if (usageCurve && !curve && !dayCurve) {
    trend.appendChild(h('div', { class: 'pl-pop-curve' },
      h('span', { class: 'f-curve-frame' },
        usageCurve,
        h('span', { class: 'fc-rep fc-rep-7j', text: tp('forfaits.days_short', { n: usageDaily ? usageDaily.length : 0 }) }),
        h('span', { class: 'fc-rep fc-rep-24h', text: '24h' }))));
  }
  if (deltas.length) {
    trend.appendChild(h('div', { class: 'pl-pop-deltas' },
      ...deltas.map(([d, tag]) => burnPill(d, tag))));
  }
  for (const f of forecasts) {
    const scope = forecasts.length > 1
      ? `${f.scope ? scopeLabel(f.scope, { short: true }) : tp('forfaits.scope_general_short')} : ` : '';
    trend.appendChild(h('div', { class: 'pl-pop-pace' }, scope, h('b', { text: f.text }), f.sub ? ` · ${f.sub}` : ''));
  }
  return trend;
}

/**
 * The footer: why the account refuses, is unmeasured or fails to read, and when it was read.
 * @param {PopoverEntry} item
 * @param {ReturnType<typeof ribbonCardModel>} model
 * @returns {HTMLElement}
 */
function popoverFoot(item, model) {
  const refusingSentence = model.state === 'refusing' && item.retry && item.retry.active
    ? tp('forfaits.refusing_retry', { duree: item.retry.duree || '' })
    : null;
  const fresh = item.fresh || null;
  const measured = fresh && parse(fresh.measured_at);
  const measuredTxt = fresh && measured
    ? tp('machines.quota_measured', {
      ago: ago(fresh.measured_at),
      quand: when(fresh.measured_at),
      par: fresh.machine ? tp('machines.quota_by', { machine: fresh.machine }) : '',
    })
    : '';
  const relTxt = fresh && fresh.reliability
    ? reliabilityLabel(fresh.reliability)
      + (fresh.reliability === 'assumed' ? tp('forfaits.estimate_note') : '')
    : '';
  // No recent Codex session (#518): a neutral muted line, never the red failure one;
  // the last observed figure stays, with its age.
  const observedTxt = item.lastObserved ? tp('forfaits.cause_codex_no_recent_observed_short') : null;
  // An account without a meter or out of service says why, in its own words (#911).
  const bareTxt = item.suspended ? tp('forfaits.suspended_tip')
    : item.unmeasured ? tp(item.unconnected === true ? 'forfaits.unconnected_tip' : 'forfaits.unmeasured_tip')
      : null;
  return h('div', { class: 'pl-pop-foot' },
    item.causeDetail || item.cause
      ? h('span', { class: 'pl-pop-err', text: tp('forfaits.measure_failing', { cause: item.causeDetail || item.cause }) })
      : h('span', { text: [refusingSentence, bareTxt, observedTxt, measuredTxt].filter(Boolean).join(' · ') }),
    relTxt ? h('span', { text: relTxt }) : null);
}

/**
 * The floating detail sheet of one ribbon entry: head, volumes, the provider's meter, the
 * trend, the footer, and the link to the subscriptions screen.
 * @param {PopoverEntry} item
 * @param {number} nowMs
 * @param {() => void} onClose
 * @returns {HTMLElement}
 */
export function renderDetailPopover(item, nowMs, onClose) {
  const pop = h('div', {
    class: 'pl-pop',
    role: 'dialog',
    'aria-label': tp('forfaits.detail_aria', { nom: item.name }),
  });
  const model = ribbonCardModel(item, nowMs);
  pop.appendChild(popoverHead(item, model, nowMs, onClose));

  const body = h('div', { class: 'pl-pop-body' });
  const volumes = popoverVolumes(item, model);
  if (volumes) body.appendChild(volumes);
  for (const node of popoverMeter(item, nowMs)) body.appendChild(node);
  const trend = popoverTrend(item, nowMs);
  if (trend) body.appendChild(trend);
  body.appendChild(popoverFoot(item, model));
  // The screen of the subscriptions holds what the sheet sums up: each account, its
  // machines, "Manual only", the attachments. Following the link closes the sheet.
  body.appendChild(h('a', { class: 'pl-pop-open', href: '/subscriptions',
    onclick: onClose }, tp('forfaits.open_subscriptions'), ' →'));
  pop.appendChild(body);
  return pop;
}

/** Positions the floating detail popover centered beneath the clicked trigger, clamped in view. */
/**
 * @param {HTMLElement|null} pop
 * @param {HTMLElement|null} host
 * @param {HTMLElement|null} anchor
 */
export function positionPopover(pop, host, anchor) {
  if (!pop || !host || !anchor) return;
  if (globalThis.matchMedia && globalThis.matchMedia('(max-width: 640px)').matches) {
    pop.style.left = '';
    pop.style.right = '';
    return;
  }
  const hr = host.getBoundingClientRect();
  const ar = anchor.getBoundingClientRect();
  const pw = pop.offsetWidth || 416;
  const vw = globalThis.innerWidth || 1920;
  let desiredLeft = ar.left + ar.width / 2 - pw / 2;
  desiredLeft = Math.max(16, Math.min(vw - pw - 16, desiredLeft));
  pop.style.right = 'auto';
  pop.style.left = `${Math.round(desiredLeft - hr.left)}px`;
}
