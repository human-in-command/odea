
export type Reply<R extends keyof import('../../../tests/front/types/api.generated.js').Routes> = import('../../../tests/front/types/api.generated.js').Reply<R>;
export type UiUsageResponse = Reply<'GET /api/v3/ui/usage'>;
export type Apiv3UsageSubscriptionsSummary = import('../../../tests/front/types/api.generated.js').Apiv3UsageSubscriptionsSummary;
export type Apiv3UsagePaidQuotaEstimate = import('../../../tests/front/types/api.generated.js').Apiv3UsagePaidQuotaEstimate;

import { clear, h } from '../core/core.ts';
import { unreadSentence } from '../core/unread-pure.ts';
import { t as tr } from '../i18n/i18n.js';
import { buildContextCostModel, buildHandoffsModel, buildHeadlineModel,
  buildSubscriptionsModel, hasUsageTopData } from './usage-top-pure.ts';
import { buildQuotaDetailModel } from './usage-quota-share-pure.ts';

let quotasExpanded = false;
const expandedQuotaKeys = new Set();

function renderHeadlineCard(model: ReturnType<typeof buildHeadlineModel>): HTMLElement|null {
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

export type PaidQuotaRow = NonNullable<ReturnType<typeof buildSubscriptionsModel>>['visiblePaid'][number];

function renderQuotaBar(r: PaidQuotaRow): HTMLElement {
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

/** Ground truth: omit drawer when model is null rather than guessing. */
function renderQuotaDrawer(model: ReturnType<typeof buildQuotaDetailModel>): HTMLElement|null {
  if (!model) return null;
  const lines = model.lines.map((ln) => h('div', { class: 'ut-qdetail' },
    h('span', { class: 'ut-qdetail-lbl', text: ln.label }),
    h('span', { class: 'ut-qdetail-val', text: ln.value })));
  return h('div', { class: 'ut-quotas-drawer' }, ...lines);
}

function renderCompactPaidRow(r: PaidQuotaRow, expandBtn: HTMLElement|null = null): HTMLElement {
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

function renderFullPaidRow(r: PaidQuotaRow, expandBtn: HTMLElement|null = null): HTMLElement {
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

function renderSubscriptionsCard(model: ReturnType<typeof buildSubscriptionsModel>, sub: Apiv3UsageSubscriptionsSummary|null|undefined, nowMs: number, quotaEstimates: Apiv3UsagePaidQuotaEstimate[] = []): HTMLElement|null {
  if (!model) return null;
  const estByAcc = new Map((quotaEstimates || []).map((e) => [e.tool_account_id, e]));
  const winByAcc = new Map(((sub && sub.paid) || []).map((w) => [w.tool_account_id, w]));

  let sectionEl: HTMLElement | null = null;
  const rerender = (focusSel?: string) => {
    const nextEl = renderSubscriptionsCard(buildSubscriptionsModel(sub, nowMs, undefined, quotasExpanded, quotaEstimates), sub, nowMs, quotaEstimates);
    if (sectionEl && nextEl) {
      sectionEl.replaceWith(nextEl);
      if (focusSel) {
        const nextBtn = (nextEl.querySelector(focusSel) as HTMLButtonElement | null);
        if (nextBtn) nextBtn.focus();
      }
    }
  };
  const drawerFor = (key: string, tier: 'paid'|'free'|'local', id: number) => {
    if (!expandedQuotaKeys.has(key)) return null;
    return renderQuotaDrawer(buildQuotaDetailModel(estByAcc.get(id), tier === 'paid' ? winByAcc.get(id) : undefined));
  };
  const expandBtnFor = (key: string) => h('button', {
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
  const wrapRow = (key: string, tier: 'paid'|'free'|'local', id: number, rowEl: HTMLElement) => h('div', { class: 'ut-qrow-wrap', 'data-quota-key': key }, rowEl, drawerFor(key, tier, id));

  let bodyEls: (HTMLElement | null)[] = [];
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

function renderHandoffsCard(model: ReturnType<typeof buildHandoffsModel>): HTMLElement|null {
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

function renderContextCostCard(model: ReturnType<typeof buildContextCostModel>): HTMLElement|null {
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

export function renderUsageTop(container: HTMLElement|null, usage: UiUsageResponse|null|undefined, nowMs: number = Date.now()) {
  if (!container) return;
  if (!hasUsageTopData(usage)) {
    container.hidden = true;
    clear(container);
    return;
  }
  const u = (usage as UiUsageResponse);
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
