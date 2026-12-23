/*
 * Odea — usage-top.js: DOM renderer for the unfiltered top half of the Usage screen
 * (lot 2 of #1336 / #1380): headline status, paid/free/local quota windows,
 * handoffs & standby counts, and average call cost by context size.
 * Pure view-models live in `usage-top-pure.js`.
 */
// @ts-check

/** @template {keyof import('../../../tests/front/types/api.generated.js').Routes} R @typedef {import('../../../tests/front/types/api.generated.js').Reply<R>} Reply */
/** @typedef {Reply<'GET /api/v3/ui/usage'>} UiUsageResponse */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3UsageSubscriptionsSummary} Apiv3UsageSubscriptionsSummary */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3UsagePaidQuotaEstimate} Apiv3UsagePaidQuotaEstimate */

import { clear, h } from '../core/core.js';
import { unreadSentence } from '../core/unread-pure.js';
import { t as tr } from '../i18n/i18n.js';
import { buildContextCostModel, buildHandoffsModel, buildHeadlineModel,
  buildSubscriptionsModel, hasUsageTopData } from './usage-top-pure.js';
import { buildQuotaDetailModel } from './usage-quota-share-pure.js';

let quotasExpanded = false;
/** Quota rows whose detail drawer is open, keyed by "<tier>:<tool_account_id>". */
const expandedQuotaKeys = new Set();

/** @param {ReturnType<typeof buildHeadlineModel>} model @returns {HTMLElement|null} */
function renderHeadlineCard(model) {
  if (!model) return null;
  const facts = model.facts.map((f) => h('div', { class: 'ut-fact' },
    h('span', { class: 'ut-fact-lbl', text: f.label }),
    h('span', { class: 'ut-fact-val', text: f.value }),
    h('span', { class: 'ut-fact-sub', text: f.sub })));
  const extra = model.extraAffected ? h('span', { class: 'ut-extra', text: model.extraAffected }) : null;
  const dot = h('span', { class: `ut-headline-dot is-${model.tone}`, 'aria-hidden': 'true' });
  return h('section', { class: `ut-card ut-headline is-${model.tone}` },
    h('div', { class: 'ut-head-row' },
      h('span', { class: 'ut-eyebrow', text: model.eyebrow }),
      h('span', { class: 'ut-meta', text: model.meta })),
    h('h2', { class: 'ut-headline-title', title: model.titleDate || undefined }, dot, h('span', { text: model.title }), extra),
    h('div', { class: 'ut-facts' }, ...facts));
}

/** @typedef {NonNullable<ReturnType<typeof buildSubscriptionsModel>>['visiblePaid'][number]} PaidQuotaRow */

/** @param {PaidQuotaRow} r @returns {HTMLElement} */
function renderQuotaBar(r) {
  const fillStyle = r.utilPct != null ? `width:${r.utilPct}%` : 'width:0%';
  const elapsedEl = r.elapsedPct != null
    ? h('span', { class: 'ut-elapsed', style: `left:${r.elapsedPct}%` })
    : null;
  return h('div', { class: 'ut-q-bar' },
    h('div', { class: 'ut-track' },
      h('div', { class: `ut-fill is-${r.tone}`, style: fillStyle }),
      elapsedEl),
    h('span', { class: 'ut-q-pct', text: r.utilText }));
}

/**
 * Renders the quota detail drawer from the pure model; absent when the model is null:
 * no number guessed (strict ground truth).
 * @param {ReturnType<typeof buildQuotaDetailModel>} model @returns {HTMLElement|null}
 */
function renderQuotaDrawer(model) {
  if (!model) return null;
  const lines = model.lines.map((ln) => h('div', { class: 'ut-qdetail' },
    h('span', { class: 'ut-qdetail-lbl', text: ln.label }),
    h('span', { class: 'ut-qdetail-val', text: ln.value })));
  return h('div', { class: 'ut-quotas-drawer' }, ...lines);
}

/** @param {PaidQuotaRow} r @param {HTMLElement|null} [expandBtn] @returns {HTMLElement} */
function renderCompactPaidRow(r, expandBtn = null) {
  return h('div', { class: `ut-qrow-compact is-${r.tone}` },
    h('div', { class: 'ut-qc-id' },
      h('span', { class: 'ut-q-name', text: r.accountLabel }),
      r.scopeWindow ? h('span', { class: 'ut-q-scope', text: r.scopeWindow }) : null,
      expandBtn),
    h('div', { class: 'ut-qc-status' },
      renderQuotaBar(r),
      h('span', { class: `ut-q-verdict is-${r.tone}`, text: r.verdictText, title: r.verdictDate || undefined })),
    h('div', { class: 'ut-qc-est' },
      h('span', { class: 'ut-qc-est-text', text: r.quotaShareText || '' }),
      r.quotaGaugeDelta ? h('span', { class: 'ut-qc-est-delta', text: r.quotaGaugeDelta }) : null,
      r.quotaMarginExceedsShare ? h('span', { class: 'ut-qc-est-margin-high', text: tr('usage.quota_share_margin_high') }) : null));
}

/** @param {PaidQuotaRow} r @param {HTMLElement|null} [expandBtn] @returns {HTMLElement} */
function renderFullPaidRow(r, expandBtn = null) {
  return h('div', { class: `ut-qrow is-${r.tone}` },
    h('div', { class: 'ut-q-acct' },
      h('span', { class: 'ut-q-name', text: r.accountLabel }),
      r.scopeWindow ? h('span', { class: 'ut-q-scope', text: r.scopeWindow }) : null,
      expandBtn),
    renderQuotaBar(r),
    h('div', { class: 'ut-q-cell ut-q-est' },
      h('span', { class: 'ut-q-est-text', text: r.quotaShareText || '' }),
      r.quotaGaugeDelta ? h('span', { class: 'ut-q-est-delta', text: r.quotaGaugeDelta }) : null),
    h('div', { class: 'ut-q-cell' },
      h('span', { class: `ut-q-verdict is-${r.tone}`, text: r.verdictText, title: r.verdictDate || undefined }),
      r.horizonSub ? h('span', { class: 'ut-q-sub', text: r.horizonSub }) : null),
    h('div', { class: 'ut-q-cell', title: r.resetDate || undefined },
      h('span', { class: 'ut-mono', text: r.resetText }),
      r.resetDate ? h('span', { class: 'ut-q-sub', text: r.resetDate }) : null),
    h('div', { class: 'ut-q-cell' },
      h('span', { class: 'ut-q-main', text: r.reserveMain }),
      r.reserveSub ? h('span', { class: 'ut-q-sub', text: r.reserveSub }) : null),
    h('div', { class: 'ut-q-cell ut-mono', text: r.cacheText }));
}

/** @param {ReturnType<typeof buildSubscriptionsModel>} model @param {Apiv3UsageSubscriptionsSummary|null|undefined} sub @param {number} nowMs @param {Apiv3UsagePaidQuotaEstimate[]} [quotaEstimates] @returns {HTMLElement|null} */
function renderSubscriptionsCard(model, sub, nowMs, quotaEstimates = []) {
  if (!model) return null;
  const estByAcc = new Map((quotaEstimates || []).map((e) => [e.tool_account_id, e]));
  const winByAcc = new Map(((sub && sub.paid) || []).map((w) => [w.tool_account_id, w]));

  /** @type {HTMLElement | null} */
  let sectionEl = null;
  /**
   * Rebuilds the card; `focusSel` restores keyboard focus where the click came from.
   * @param {string} [focusSel]
   */
  const rerender = (focusSel) => {
    const nextEl = renderSubscriptionsCard(buildSubscriptionsModel(sub, nowMs, undefined, quotasExpanded, quotaEstimates), sub, nowMs, quotaEstimates);
    if (sectionEl && nextEl) {
      sectionEl.replaceWith(nextEl);
      if (focusSel) {
        const nextBtn = /** @type {HTMLButtonElement | null} */ (nextEl.querySelector(focusSel));
        if (nextBtn) nextBtn.focus();
      }
    }
  };
  /**
   * Detail drawer under a row, only when a measured estimate exists (never guessed).
   * @param {string} key @param {'paid'|'free'|'local'} tier @param {number} id
   */
  const drawerFor = (key, tier, id) => {
    if (!expandedQuotaKeys.has(key)) return null;
    return renderQuotaDrawer(buildQuotaDetailModel(estByAcc.get(id), tier === 'paid' ? winByAcc.get(id) : undefined));
  };
  /** @param {string} key */
  const expandBtnFor = (key) => h('button', {
    class: 'ut-expand-btn',
    type: 'button',
    'aria-expanded': String(expandedQuotaKeys.has(key)),
    text: tr(expandedQuotaKeys.has(key) ? 'usage.quota_detail_collapse' : 'usage.quota_detail_expand'),
    onclick: () => {
      if (expandedQuotaKeys.has(key)) expandedQuotaKeys.delete(key);
      else expandedQuotaKeys.add(key);
      rerender(`[data-quota-key="${key}"] .ut-expand-btn`);
    },
  });
  /**
   * Wraps a row and its drawer (absent drawer = nothing to detail).
   * @param {string} key @param {'paid'|'free'|'local'} tier @param {number} id @param {HTMLElement} rowEl
   */
  const wrapRow = (key, tier, id, rowEl) => h('div', { class: 'ut-qrow-wrap', 'data-quota-key': key }, rowEl, drawerFor(key, tier, id));

  /** @type {(HTMLElement | null)[]} */
  let bodyEls = [];
  if (!model.expanded) {
    if (model.visiblePaid.length > 0) {
      bodyEls = [h('div', { class: 'ut-qlist-compact' },
        ...model.visiblePaid.map((r) => wrapRow(`paid:${r.toolAccountId}`, 'paid', r.toolAccountId,
          renderCompactPaidRow(r, expandBtnFor(`paid:${r.toolAccountId}`)))))];
    } else if (model.emptyPressureText) {
      bodyEls = [h('p', { class: 'ut-quotas-hold', text: model.emptyPressureText })];
    }
  } else {
    const paidRows = model.visiblePaid.map((r) => wrapRow(`paid:${r.toolAccountId}`, 'paid', r.toolAccountId,
      renderFullPaidRow(r, expandBtnFor(`paid:${r.toolAccountId}`))));
    const paidHeader = paidRows.length > 0 ? h('div', { class: 'ut-qhead' },
      h('span', { text: model.columns.account }),
      h('span', { text: model.columns.used }),
      h('span', { text: model.columns.share }),
      h('span', { text: model.columns.horizon }),
      h('span', { text: model.columns.reset }),
      h('span', { text: model.columns.reserve }),
      h('span', { text: model.columns.cache })) : null;

    const tierRows = [...model.visibleFree, ...model.visibleLocal].map((a) => wrapRow(`${a.tier}:${a.toolAccountId}`, a.tier, a.toolAccountId,
      h('div', { class: `ut-tier-row is-${a.tier}` },
        h('div', { class: 'ut-tier-id' },
          h('span', { class: 'ut-tier-badge', text: a.tierLabel }),
          h('span', { class: 'ut-tier-name', text: a.accountLabel }),
          h('span', { class: `ut-tier-avail ${a.available ? 'is-on' : 'is-off'}`, text: a.statusLabel }),
          a.outsideQuota ? h('span', { class: 'ut-tier-outside-quota', text: a.outsideQuotaText }) : null,
          expandBtnFor(`${a.tier}:${a.toolAccountId}`)),
        h('div', { class: 'ut-tier-stats' },
          h('span', { text: a.activity24h }),
          h('span', { text: a.activity7d }),
          h('span', { class: 'ut-tier-last', text: a.lastActivityText })))));

    bodyEls = [
      paidHeader,
      paidRows.length > 0 ? h('div', { class: 'ut-qlist' }, ...paidRows) : null,
      tierRows.length > 0 ? h('div', { class: 'ut-tier-list' }, ...tierRows) : null,
    ];
  }

  const toggleBtn = model.toggleLabel ? h('button', {
    class: 'ut-quotas-toggle',
    type: 'button',
    'aria-expanded': String(model.expanded),
    text: model.toggleLabel,
    onclick: () => {
      quotasExpanded = !quotasExpanded;
      rerender('.ut-quotas-toggle');
    },
  }) : null;

  sectionEl = h('section', { class: 'ut-card ut-quotas' },
    h('div', { class: 'ut-head-row' },
      h('h3', { class: 'ut-card-title', text: model.title }),
      h('span', { class: 'ut-meta', text: model.period })),
    ...bodyEls,
    toggleBtn);
  return sectionEl;
}

/** @param {ReturnType<typeof buildHandoffsModel>} model @returns {HTMLElement|null} */
function renderHandoffsCard(model) {
  if (!model) return null;
  const causes = model.causes.map((c) => h('div', { class: 'ut-cause' },
    h('span', { class: 'ut-cause-lbl', text: c.label }),
    h('span', { class: 'ut-cause-val', text: c.ratio }),
    c.failedText ? h('span', { class: 'ut-cause-fail', text: c.failedText }) : null,
    h('span', { class: 'ut-cause-med', text: c.medianText })));
  const sleepRow = model.sleepItems.length > 0 ? h('div', { class: 'ut-sleep' },
    h('span', { class: 'ut-sleep-lbl', text: model.sleepLabel }),
    h('div', { class: 'ut-sleep-nums' }, ...model.sleepItems.map((s) => h('span', { class: 'ut-sleep-chip', text: s })))) : null;
  return h('section', { class: 'ut-card ut-handoffs' },
    h('div', { class: 'ut-head-row' },
      h('h3', { class: 'ut-card-title', text: model.title }),
      h('span', { class: 'ut-meta', text: model.period })),
    h('p', { class: 'ut-handoff-total', text: model.totalLine }),
    causes.length > 0 ? h('div', { class: 'ut-causes' }, ...causes) : null,
    sleepRow);
}

/** @param {ReturnType<typeof buildContextCostModel>} model @returns {HTMLElement|null} */
function renderContextCostCard(model) {
  if (!model) return null;
  const rows = model.buckets.map((b) => h('div', { class: 'ut-bucket' },
    h('span', { class: 'ut-bucket-lbl', text: b.label }),
    h('div', { class: 'ut-bucket-bar' },
      h('div', { class: 'ut-bucket-fill', style: `width:${b.barPct}%` })),
    h('span', { class: 'ut-bucket-cost', text: b.costText }),
    h('span', { class: 'ut-bucket-calls', text: b.callsText })));
  return h('section', { class: 'ut-card ut-ctxcost' },
    h('div', { class: 'ut-head-row' },
      h('h3', { class: 'ut-card-title', text: model.title })),
    h('p', { class: 'ut-sub-note', text: model.subtitle }),
    rows.length > 0 ? h('div', { class: 'ut-buckets' }, ...rows) : null);
}

/**
 * Renders points 1 to 4 of the Usage screen into `container`.
 * Hides the container cleanly when none of the lot 1 top fields are served yet.
 * @param {HTMLElement|null} container
 * @param {UiUsageResponse|null|undefined} usage
 * @param {number} [nowMs]
 */
export function renderUsageTop(container, usage, nowMs = Date.now()) {
  if (!container) return;
  if (!hasUsageTopData(usage)) {
    container.hidden = true;
    clear(container);
    return;
  }
  const u = /** @type {UiUsageResponse} */ (usage);
  container.hidden = false;
  const headlineEl = renderHeadlineCard(buildHeadlineModel(u.headline, nowMs, undefined, u.subscriptions));
  const subsEl = renderSubscriptionsCard(buildSubscriptionsModel(u.subscriptions, nowMs, undefined, quotasExpanded, u.quota_estimates, u.unread), u.subscriptions, nowMs, u.quota_estimates);
  const handoffsEl = renderHandoffsCard(buildHandoffsModel(u.handoffs));
  const ctxCostEl = renderContextCostCard(buildContextCostModel(u.context_cost));

  const sideEl = (handoffsEl || ctxCostEl)
    ? h('div', { class: 'ut-side' }, handoffsEl, ctxCostEl)
    : null;
  const splitEl = (subsEl || sideEl)
    ? h('div', { class: `ut-split${subsEl && sideEl ? '' : ' is-single'}` }, subsEl, sideEl)
    : null;

  const sentence = unreadSentence(u.unread);
  const notice = sentence ? h('div', { class: 'error-line', role: 'status', text: sentence }) : null;
  clear(container).appendChild(h('div', { class: 'ut-wrap' }, notice, headlineEl, splitEl));
}
