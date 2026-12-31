// Leaf module: never import subscriptions.js (avoids circular imports).
import { errorStatus } from '../core/core-pure.ts';

export type Reply<R extends keyof import('../../../tests/front/types/api.generated.js').Routes> = import('../../../tests/front/types/api.generated.js').Reply<R>;

/** Server may send null for machines/quotas; intersected with SubscriptionAccount for shared helpers. */
export type SubAccount = import('../plans/account-quota-pure.ts').SubscriptionAccount & Omit<import('../../../tests/front/types/api.generated.js').Apiv3OverviewToolAccount, 'plan' | 'machines' | 'quotas'> & {
   machines?: MachineEntry[], quotas?: OverviewQuota[]
 };

export type QuotaWindow = import('../plans/plan-metering-core-pure.ts').QuotaWindow;
export type OverviewQuota = import('../../../tests/front/types/api.generated.js').Apiv3OverviewQuota;
export type MachineEntry = import('../../../tests/front/types/api.generated.js').Apiv3ToolAccountMachineEntry;
export type PanelView = import('../../../tests/front/types/api.generated.js').ToolaccountsLevelsPanelJSON;

/** Narrow shared QuotaMachine[] to overview MachineEntry[]. */
function machinesOf(c: SubAccount): MachineEntry[] {
  return (((c.machines || []) as unknown) as MachineEntry[]);
}

function quotasOf(c: SubAccount): OverviewQuota[] {
  return (((c.quotas || []) as unknown) as OverviewQuota[]);
}

function measuredBefore(q: OverviewQuota, m: OverviewQuota): boolean {
  return q.measured_at != null && m.measured_at != null && q.measured_at < m.measured_at;
}

/** One quota window of an account: its measure (QuotaWindow) and its overview fields. */
export type PoolQuota = QuotaWindow & OverviewQuota;

export type MarkToggle = {on: boolean, label: string, ariaLabel: string, cssClass: string, body: object,
   tip?: string, noopWhenOn?: boolean};

export type QuotaPool = {scope?: string, quotas: PoolQuota[]};

export type PoolView = {primary: PoolQuota|null, primaryGroup: QuotaPool|null, secondaryPools: QuotaPool[],
   secondaryCount: number, pct: number|null, tier: string};

import { ago, api, clear, errorBox, h, parse, span, toolName, when } from '../core/core.ts';
import { tn, tp } from '../i18n/i18n-pure.ts';
import { formatDecimal, formatInteger, formatPercent } from '../core/formats-pure.ts';
import {
  accountArbitrationMode,
  arbitrationModeSteps,
  quotaLevelTier,
  QUOTA_WINDOW_KEYS,
} from '../plans/account-quota-pure.ts';
import { action } from '../machines/machines.ts';
import {
  accountMarkToggles,
  isLocalAccount,
  machineReadFailed,
  machineState,
  quotaUnmeasured,
  reliability,
} from '../machines/machines-pure.ts';
import { refreshPlans } from '../plans/plans.ts';
import {
  offeredSubscriptionCacheChoices,
  subscriptionCacheBlock,
  subscriptionCacheSelector,
} from '../plans/prompt-cache-pure.ts';
import { providerCache, TOOLS } from '../core/tools.ts';
import { isMultiQuota, quotaGaugeBlocks } from './subscriptions-quota-rows.ts';
import { levelBoxes } from './subscriptions-levels-box.ts';
import { accessDrawerSection } from './machine-access.ts';
import { consumptionDrawerSection } from './key-consumption.ts';
import { keyDrawerSection } from './managed-key.ts';
import {
  accountLiveUsage,
  compactTokens,
  localizeCause,
  quotaDisplay,
  scopeLabel,
} from '../plans/plan-metering.ts';
import { accountFilling, trendPaths } from '../plans/levels-panel-pure.ts';
import {
  accountToolOptions,
  localAccountStatus,
  subscriptionShortName,
} from '../plans/subscription-models-pure.ts';
import { toolIcon } from '../machines/tool-icons.ts';
import {
  accountIconKey,
  accountPlanSubtitle,
  accountPrimaryQuota,
  drawerMergeSuggestion,
} from './subscriptions-view-pure.ts';

const WINDOW: Record<string, string> = QUOTA_WINDOW_KEYS;
const TILE_WINDOW: Record<string, string> = {
  '5h': 'machines.window_5h_cap', week: 'machines.week_cap', cycle: 'machines.cycle_cap',
  day: 'machines.window_day_cap', jour: 'machines.window_day_cap',
};
const BILLING_TIER_OPTIONS = [
  { value: 'free', key: 'abonnements.tier_free' },
  { value: 'paid', key: 'abonnements.tier_paid' },
];
const SPARK_W = 380;
const SPARK_H = 38;

/** Casts accountPrimaryQuota()'s generic object pools to PoolView. */
export function accountPools(c: SubAccount): PoolView {
  return (accountPrimaryQuota(c) as PoolView);
}

export function asLevelsView(view: PanelView | null): import('../plans/levels-panel-pure.ts').LevelsPanelView | null {
  return (view as import('../plans/levels-panel-pure.ts').LevelsPanelView | null);
}

function dueDate(iso: string|null|undefined): string|null {
  const d = parse(iso);
  if (!d) return null;
  const s = (d.getTime() - Date.now()) / 1000;
  return s > 0 ? tp('machines.due_in', { duree: span(s) }) : tp('machines.past_reset', { ago: ago(iso) });
}

function tileQuota(q: PoolQuota, { secondary = false, poolName = '' }: {secondary?: boolean, poolName?: string} = {}) {
  const amount = q.unit === 'amount';
  const d = quotaDisplay(q, { style: 'full' });
  const pct = d.pct;
  const past = !!(q.resets_at && Date.parse(q.resets_at) <= Date.now());
  const tier = secondary ? 'secondary' : (past || amount || pct == null || q.outdated ? 'inconnue' : quotaLevelTier(q.level));
  const windowKey = TILE_WINDOW[q.window] || WINDOW[q.window];
  const name = windowKey ? tp(windowKey) : q.window;
  const headText = poolName ? `${poolName} · ${name}` : name;
  const title = [
    d.detail,
    tp('machines.quota_source', { source: q.source }),
    tp('machines.quota_reliability', { fiabilite: reliability(q.reliability) }),
    tp('machines.quota_measured', {
      ago: ago(q.measured_at),
      quand: when(q.measured_at),
      par: q.machine ? tp('machines.quota_by', { machine: q.machine }) : '',
    }),
    q.resets_at ? tp('machines.quota_reset', { quand: when(q.resets_at) }) : null,
  ].filter(Boolean).join('\n');
  return h('div', { class: `cp-fen ${tier}${secondary ? ' is-secondary' : ''}`, title },
    h('div', { class: 'cp-fen-h' },
      h('span', { text: headText }),
      h('b', { text: d.main })),
    amount ? null : h('div', {
      class: 'cp-fen-bar',
      role: 'img',
      'aria-label': tp('machines.quota_used_aria', { nom: headText, pct: formatDecimal(pct ?? 0, 1) }),
    }, h('i', { style: `width:${Math.max(0, Math.min(100, pct ?? 0))}%` })),
    d.detail ? h('small', { class: 'cp-fen-remise cp-fen-count', text: d.detail }) : null,
    q.resets_at ? h('small', { class: 'cp-fen-remise' },
      tp('machines.quota_reset_short', { quand: when(q.resets_at) }),
      h('span', { text: ` · ${dueDate(q.resets_at)}` })) : null);
}

export function localStatusBlock(c: SubAccount) {
  const st = localAccountStatus(c);
  if (!st) return null;
  return h('div', { class: `cp-local is-${st.state}` },
    h('span', { class: 'cp-local-state' },
      h('span', { class: 'cp-local-dot', 'aria-hidden': 'true' }),
      h('b', { text: st.label })),
    st.slotsText ? h('span', { class: 'cp-local-slots', 'aria-label': st.slotsAria, text: st.slotsText }) : null);
}

function accountName(c: SubAccount): string {
  const who = machinesOf(c).map((p) => p.machine).join(', ');
  return `${c.provider_label} · ${c.label} — ${c.local_to ? tp('machines.account_local_to', { machine: c.local_to })
    : tp('machines.account_identified', { lu: who ? tp('machines.account_read_by_who', { qui: who }) : '' })}`;
}

function attachment(c: SubAccount, all: SubAccount[], onReload: () => Promise<void>) {
  const msg = h('div', { class: 'inv-msg', role: 'status' });
  const blocks: HTMLElement[] = [];
  const dup = drawerMergeSuggestion(c, all);
  if (dup && dup.source.id != null && dup.target.id != null) {
    const sourceId = dup.source.id;
    const targetId = dup.target.id;
    const b = h('button', {
      class: 'btn small sp-dup-btn',
      type: 'button',
      text: tp(dup.isSource ? 'abonnements.dup_drawer_merge_into' : 'abonnements.dup_drawer_absorb', { other: dup.otherLabel }),
    });
    b.addEventListener('click', () => action([b], msg, () =>
      (api('POST', `/api/v3/ui/tool-accounts/${sourceId}/attach`, { to: targetId }) as Promise<Reply<'POST /api/v3/ui/tool-accounts/{account_id}/attach'>>), onReload));
    blocks.push(h('div', { class: 'sp-dup-inline' },
      h('span', { text: tp('abonnements.dup_drawer_note', { other: dup.otherLabel, window: dup.windowLabel }) }),
      b));
  }
  for (const r of c.attached || []) {
    const b = h('button', { class: 'btn small', type: 'button', text: tp('machines.detach') });
    b.addEventListener('click', () => action([b], msg, () =>
      (api('POST', `/api/v3/ui/tool-accounts/${c.id}/detach`, { machine: r.machine }) as Promise<Reply<'POST /api/v3/ui/tool-accounts/{account_id}/detach'>>), onReload));
    blocks.push(h('div', { class: 'agent-meta cpt-attach' },
      h('span', { text: tp('machines.account_linked_here', { machine: r.machine, par: r.set_by, quand: when(r.set_at) }) }), b));
  }
  const others = all
    .filter((x) => x.id !== c.id && x.provider === c.provider)
    .sort((a, b) => Number(!!b.stable_identifier) - Number(!!a.stable_identifier));
  if (others.length) {
    const id = `ratt-${c.id}`;
    const sel = h('select', { id, class: 'cpt-sel' },
      others.map((x) => h('option', { value: String(x.id), text: accountName(x) })));
    const b = h('button', { class: 'btn small', type: 'button', text: tp('machines.link') });
    b.addEventListener('click', () => action([b, sel], msg, () =>
      (api('POST', `/api/v3/ui/tool-accounts/${c.id}/attach`, { to: Number(sel.value) }) as Promise<Reply<'POST /api/v3/ui/tool-accounts/{account_id}/attach'>>), onReload));
    blocks.push(h('div', { class: 'cpt-attach' },
      h('label', { for: id, class: 'agent-meta', text: tp('machines.same_account_as') }), sel, b));
  }
  return blocks.length ? h('div', { class: 'cpt-attaches' }, blocks, msg) : null;
}

function arbitrationSelector(c: SubAccount, msg: HTMLElement, onReload: () => Promise<void>) {
  const mode = accountArbitrationMode(c);
  const accountLabel = c.label || c.provider_label || c.provider || '';
  const pathFor = (kind: string): string => (kind === 'suspended' ? `/api/v3/ui/tool-accounts/${c.id}/suspended`
    : kind === 'manual_only' ? `/api/v3/ui/tool-accounts/${c.id}/manual-only`
      : `/api/v3/ui/tool-accounts/${c.id}/auto-pick`);
  const modes: string[][] = [['auto', 'abonnements.arb_auto'], ['manual', 'abonnements.arb_manual'],
    ['suspended', 'abonnements.arb_suspended']];
  const buttons: HTMLButtonElement[] = modes.map(([value, key]) => {
    const on = mode === value;
    const b = h('button', {
      type: 'button', class: on ? 'on' : null, 'data-mode': value,
      'aria-pressed': String(on), text: tp(key),
    });
    b.addEventListener('click', () => on || action(buttons, msg, async () => {
      for (const step of arbitrationModeSteps(c, value)) await api('POST', pathFor(step.kind), step.body);
      refreshPlans();
    }, onReload));
    return b;
  });
  return h('div', { class: 'sp-arb-box' },
    h('span', { class: 'sp-h', text: tp('abonnements.arb_aria', { account: '' }).replace(/\s+de\s*$/i, '').replace(/\s+of\s*$/i, '') }),
    h('div', { class: 'sp-arb' },
      h('div', { class: 'sp-seg', role: 'group', 'aria-label': tp('abonnements.arb_aria', { account: accountLabel }) }, buttons)));
}

function preferredToolSelector(c: SubAccount, all: SubAccount[], msg: HTMLElement, onReload: () => Promise<void>) {
  const id = `sp-tool-${c.id}`;
  const opts = accountToolOptions(c);
  const sel = h('select', {
    id,
    class: `sp-model cp-tool-sel${c.preferred_tool ? '' : ' none'}`,
    'aria-label': tp('abonnements.tool_used_aria', { compte: subscriptionShortName(c, all) }),
  }, opts.map((o) => h('option', { value: o.value, text: o.label })));
  sel.value = c.preferred_tool || '';
  sel.addEventListener('change', async () => {
    const prev = c.preferred_tool || '';
    sel.disabled = true;
    clear(msg);
    try {
      await (api('POST', `/api/v3/ui/tool-accounts/${c.id}/preferred-tool`, { preferred_tool: sel.value }) as Promise<Reply<'POST /api/v3/ui/tool-accounts/{account_id}/preferred-tool'>>);
      refreshPlans();
      await onReload();
    } catch (e) {
      sel.value = prev;
      sel.disabled = false;
      if (errorStatus(e) !== 401) msg.appendChild(errorBox(e));
    }
  });
  return h('div', { class: 'cp-tool-row' },
    h('label', { for: id, class: 'sp-h', text: tp('abonnements.tool_used') }),
    sel);
}

function billingTierChoice(c: SubAccount, all: SubAccount[], msg: HTMLElement, onReload: () => Promise<void>) {
  if (isLocalAccount(c)) return null;
  const effective = (c.effective_billing_tier || c.billing_tier) === 'free' ? 'free' : 'paid';
  const buttons: HTMLButtonElement[] = BILLING_TIER_OPTIONS.map((opt) => {
    const on = effective === opt.value;
    const b = h('button', {
      type: 'button',
      class: on ? 'on' : null,
      'aria-pressed': String(on),
      text: tp(opt.key),
    });
    b.addEventListener('click', () => on || action(buttons, msg, async () => {
      await (api('POST', `/api/v3/ui/tool-accounts/${c.id}/billing-tier`, { billing_tier_override: opt.value }) as Promise<Reply<'POST /api/v3/ui/tool-accounts/{account_id}/billing-tier'>>);
      refreshPlans();
    }, onReload));
    return b;
  });
  return h('div', { class: 'sp-tier' },
    h('span', { class: 'sp-h', text: tp('abonnements.billing_tier') }),
    h('div', { class: 'sp-seg', role: 'group', 'aria-label': tp('abonnements.billing_tier_aria', { compte: subscriptionShortName(c, all) }) }, buttons));
}

function accountMarks(c: SubAccount, msg: HTMLElement, onReload: () => Promise<void>) {
  const marks = accountMarkToggles(c);
  const button = (m: MarkToggle) => {
    const b = h('button', {
      class: m.cssClass,
      type: 'button',
      'aria-pressed': String(m.on),
      'aria-label': m.ariaLabel,
      title: m.tip || marks.zdrTip,
      text: m.label,
    });
    b.addEventListener('click', () => {
      if (m.on && m.noopWhenOn) return;
      action([b], msg, () => (api('POST', `/api/v3/ui/tool-accounts/${c.id}/marks`, m.body) as Promise<Reply<'POST /api/v3/ui/tool-accounts/{account_id}/marks'>>), onReload);
    });
    return b;
  };
  return h('div', { class: 'cp-marks' },
    h('span', { class: 'cp-mark-group', role: 'group', 'aria-label': marks.zdrTip, title: marks.zdrTip },
      h('span', { class: 'cp-mark-name', text: 'ZDR' }), marks.zdr.map(button)),
    button(marks.supervised),
    marks.supervised.on ? h('span', { class: 'cp-mark-name', text: tp('abonnements.supervised_note') }) : null);
}

function subscriptionToolCacheChoices(c: SubAccount): ReadonlyArray<readonly string[] | undefined> {
  if (c.preferred_tool) return [TOOLS[c.preferred_tool]?.promptCache?.choices];
  const connected = [...new Set(machinesOf(c).flatMap((m) => m.tools || []))];
  if (connected.length) return connected.map((t) => TOOLS[t]?.promptCache?.choices);
  return Object.values(TOOLS)
    .filter((t) => t.provider === c.provider)
    .map((t) => t.promptCache?.choices);
}

function cacheSection(c: SubAccount, all: SubAccount[], msg: HTMLElement, onReload: () => Promise<void>) {
  const cache = providerCache(c.provider);
  const providerSpec = cache?.promptCache?.[c.type ?? ''];
  const local = isLocalAccount(c);
  const offered = offeredSubscriptionCacheChoices(providerSpec?.choices, subscriptionToolCacheChoices(c));
  const selector = subscriptionCacheSelector(providerSpec, cache?.cacheRatios, local, offered, c.prompt_cache_ttl);
  const block = subscriptionCacheBlock(providerSpec, cache?.cacheRatios, local, { hidePriceRows: !!selector });
  let choiceBlock: HTMLElement | null = null;
  if (selector) {
    const buttons: HTMLButtonElement[] = selector.options.map((opt) => {
      const b = h('button', {
        type: 'button',
        class: `sp-dr-cache-opt${opt.selected ? ' on' : ''}`,
        'aria-pressed': String(opt.selected),
      },
      h('span', { class: 'sp-dr-cache-opt-lbl', text: opt.label }),
      opt.price ? h('span', { class: 'sp-dr-cache-opt-price', text: opt.price }) : null);
      b.addEventListener('click', () => opt.selected || action(buttons, msg, async () => {
        await (api('POST', `/api/v3/ui/tool-accounts/${c.id}/prompt-cache-ttl`, {
          prompt_cache_ttl: opt.value || null,
        }) as Promise<Reply<'POST /api/v3/ui/tool-accounts/{account_id}/prompt-cache-ttl'>>);
        refreshPlans();
      }, onReload));
      return b;
    });
    choiceBlock = h('div', { class: 'sp-dr-cache-choice' },
      h('span', { class: 'sp-h', text: selector.label }),
      h('div', {
        class: 'sp-dr-cache-opts',
        role: 'group',
        'aria-label': tp('cache.choice_aria', { account: subscriptionShortName(c, all) }),
      }, buttons),
      selector.billedNote ? h('p', { class: 'sp-dr-cache-note faint', text: selector.billedNote }) : null);
  }
  return h('div', { class: 'sp-dr-sec sp-dr-cache' },
    h('div', { class: 'sp-dr-sec-h' }, h('span', { text: tp('abonnements.drawer_cache') })),
    h('dl', { class: 'sp-dr-cache-rows' }, ...block.rows.flatMap((r) => [h('dt', { text: r.label }), h('dd', { text: r.text })])),
    choiceBlock,
    h('p', { class: 'sp-dr-cache-origin faint' },
      h('span', { text: block.origin.source ? `${block.origin.text} ` : block.origin.text }),
      block.origin.source ? h('a', { href: block.origin.source, target: '_blank', rel: 'noopener noreferrer', text: tp('cache.source') }) : null));
}

function fillingHistoryBlock(c: SubAccount, view: PanelView | null, live: ReturnType<typeof accountLiveUsage>) {
  const p = accountFilling(asLevelsView(view), c.id, c.provider);
  const u7 = live.usage7d;
  if (!p && !u7) return null;
  const svg = (() => {
    const series = (p && Array.isArray(p.history) && p.history.length >= 2) ? p.history
      : (u7 && Array.isArray(u7.daily) && u7.daily.length >= 2 ? u7.daily : null);
    if (!series) return null;
    const { line, area } = trendPaths(series, SPARK_W, SPARK_H);
    const el = (name: string, attrs: Record<string, string>) => {
      const n = document.createElementNS('http://www.w3.org/2000/svg', name);
      for (const [k, v] of Object.entries(attrs)) n.setAttribute(k, v);
      return n;
    };
    const node = el('svg', { viewBox: `0 0 ${SPARK_W} ${SPARK_H}`, preserveAspectRatio: 'none', class: 'lv-spark', 'aria-hidden': 'true' });
    const rule = (y: string, cls: string) => el('line', { x1: '0', x2: String(SPARK_W), y1: y, y2: y, class: cls });
    node.append(rule('1.5', 'lv-spark-top'), rule(String(SPARK_H - 1), 'lv-spark-base'),
      el('path', { d: area, class: 'lv-spark-area' }), el('path', { d: line, class: 'lv-spark-line' }));
    return node;
  })();
  const usageRight = u7 && ((u7.tokens ?? 0) > 0 || (u7.sessions ?? 0) > 0)
    ? `${compactTokens(u7.tokens ?? 0)} · ${formatInteger(u7.sessions || 0)} sess.`
    : null;
  return h('div', { class: 'sp-dr-sec' },
    h('div', { class: 'sp-dr-sec-h' },
      h('span', { text: tp('abonnements.drawer_history') }),
      usageRight ? h('b', { text: usageRight }) : null),
    h('div', { class: 'sp-filling' },
      p ? h('div', { class: 'sp-filling-h' },
        h('span', { class: 'sp-h', text: tp('abonnements.filling') }),
        p.filling == null ? null : h('b', { text: formatPercent(p.filling, 0) }),
        p.trend ? h('i', { title: tp('levels.trend_tip'), text: p.trend }) : null) : null,
      svg,
      u7?.unreadable ? h('div', { class: 'cp-unmeasured', text: tp('unread.value') }) : null));
}

function windowsSection(c: SubAccount, live: ReturnType<typeof accountLiveUsage>) {
  const local = isLocalAccount(c);
  const unmeasured = quotaUnmeasured(c);
  const readable = c.quota_readable && c.quota_readable.state === 'yes';
  const marker = quotasOf(c).reduce((m, q) => (!m || measuredBefore(q, m) ? q : m), (null as OverviewQuota | null));
  const info = accountPools(c);
  const blocks: HTMLElement[] = [];

  if (isMultiQuota(c)) blocks.push(...quotaGaugeBlocks(c));
  else if (info.primaryGroup) {
    const primaryLabel = info.primaryGroup.scope ? scopeLabel(info.primaryGroup.scope) : '';
    blocks.push(h('div', { class: 'sp-dr-pool-block' },
      info.secondaryCount > 0 ? h('div', { class: 'sp-dr-pool-h' },
        h('span', { text: primaryLabel || tp('abonnements.pool_primary') }),
        h('span', { class: 'sp-pill sp-pill-pri', text: tp('abonnements.pool_primary') })) : null,
      h('div', { class: 'cp-fens' }, info.primaryGroup.quotas.map((q) => tileQuota(q)))));
    for (const sec of info.secondaryPools) {
      const secName = sec.scope ? scopeLabel(sec.scope) : tp('abonnements.pool_secondary');
      blocks.push(h('div', { class: 'sp-dr-pool-block is-secondary' },
        h('div', { class: 'sp-dr-pool-h' },
          h('span', { text: secName }),
          h('span', { class: 'sp-pill', text: tp('abonnements.pool_secondary') })),
        h('div', { class: 'cp-fens' }, sec.quotas.map((q) => tileQuota(q, { secondary: true })))));
    }
  } else if (local) {
    blocks.push(localStatusBlock(c));
  } else if (unmeasured) {
    const u24 = live.usage24h;
    if (u24?.unreadable) blocks.push(h('div', { class: 'cp-unmeasured', text: tp('unread.value') }));
    const has24 = !!(u24 && ((u24.tokens || 0) > 0 || (u24.requests || 0) > 0));
    if (has24) {
      blocks.push(h('div', { class: 'sp-dr-unm-live' },
        h('div', { class: 'sp-dr-unm-top' },
          h('span', { text: tp('abonnements.usage_24h_activity', { req: formatInteger(u24.requests || 0) }) }),
          h('b', { text: compactTokens(u24.tokens || 0) })),
        live.retry ? h('small', { class: 'sp-retry-txt', text: live.retry.label }) : null));
    }
    blocks.push(h('div', { class: 'cp-unmeasured', title: tp('machines.quota_unmeasured_tip'), text: tp('machines.quota_unmeasured') }));
  } else if (!readable) {
    blocks.push(h('div', {
      class: 'agent-meta warn-line',
      text: tp('machines.quota_unreadable', {
        raison: (c.quota_readable && localizeCause(c.quota_readable.code || (c.quota_readable.reason ? 'read_failed' : null))) || tp('machines.reason_unknown'),
        suite: marker ? tp('machines.quota_last_real', { quand: when(marker.measured_at) }) : '',
      }),
    }));
  }

  return h('div', { class: 'sp-dr-sec' },
    h('div', { class: 'sp-dr-sec-h' }, h('span', { text: tp('abonnements.drawer_windows') })),
    ...blocks.filter(Boolean));
}

function endSubscriptionSection(c: SubAccount, msg: HTMLElement, onClose: () => void, onReload: () => Promise<void>) {
  const row = h('div', { class: 'cp-end-row' });
  const showIdle = () => {
    const startBtn = h('button', { class: 'btn small', type: 'button', text: tp('abonnements.end_btn') });
    startBtn.addEventListener('click', showConfirm);
    clear(row).appendChild(startBtn);
  };
  const showConfirm = () => {
    const yes = h('button', { class: 'btn small danger', type: 'button', text: tp('abonnements.end_confirm') });
    const no = h('button', { class: 'btn small', type: 'button', text: tp('common.cancel'), onclick: showIdle });
    yes.addEventListener('click', () => action([yes, no], msg, async () => {
      await (
        api('POST', `/api/v3/ui/tool-accounts/${c.id}/end`, {}) as Promise<Reply<'POST /api/v3/ui/tool-accounts/{account_id}/end'>>);
      refreshPlans();
    }, async () => {
      onClose();
      await onReload();
    }));
    clear(row).append(yes, ' ', no);
  };
  showIdle();
  return h('div', { class: 'sp-dr-sec' },
    h('div', { class: 'sp-dr-sec-h' }, h('span', { text: tp('abonnements.drawer_end_section') })),
    h('p', { class: 'faint', text: tp('abonnements.end_notice') }),
    row);
}

export function renderAccountDrawer({ account: c, all, view, onClose, onReload }: {account: SubAccount, all: SubAccount[], view: PanelView | null, onClose: () => void, onReload: () => Promise<void>}) {
  const manualMsg = h('div', { class: 'inv-msg', role: 'status' });
  const live = accountLiveUsage(c, Date.now());
  const name = subscriptionShortName(c, all);
  const marker = quotasOf(c).reduce((m, q) => (!m || measuredBefore(q, m) ? q : m), (null as OverviewQuota | null));
  const machineEntry = (p: MachineEntry, i: number) => [i ? ', ' : '', h('b', { text: p.machine }),
    p.tools && p.tools.length ? h('span', { class: 'faint', text: ` (${p.tools.map(toolName).join(', ')})` }) : null,
    p.state !== 'confirmed' ? h('span', { class: 'faint', text: ` — ${machineState(p.state)}` }) : null,
    machineReadFailed(p) ? h('span', { class: 'warn-line', title: localizeCause(p.error_code || 'read_failed') || '', text: tp('machines.poste_failed') }) : null];
  const mainM = machinesOf(c).find((p) => p.machine === c.main);
  const otherMs = machinesOf(c).filter((p) => p !== mainM);
  const consumers = mainM
    ? [tp('machines.account_read_by'), ...machineEntry(mainM, 0), h('span', { class: 'faint', text: tp('machines.account_main_machine') }),
      ...(otherMs.length ? [tp('machines.account_also_used'), ...otherMs.flatMap(machineEntry)] : [])]
    : [tp('machines.account_consumed_by'), ...machinesOf(c).flatMap(machineEntry)];

  const closeBtn = h('button', {
    class: 'sp-dr-close',
    type: 'button',
    'aria-label': tp('abonnements.drawer_close'),
    title: tp('abonnements.drawer_close'),
    text: '×',
  });
  closeBtn.addEventListener('click', onClose);

  return h('aside', {
    class: 'sp-drawer',
    role: 'region',
    'aria-label': tp('abonnements.drawer_aria', { compte: name }),
    dataset: { accountId: String(c.id) },
  },
  h('div', { class: 'sp-dr-head' },
    h('span', { class: 'sp-dr-icon', 'aria-hidden': 'true' }, toolIcon(accountIconKey(c))),
    h('div', { class: 'sp-dr-title' },
      h('h2', null,
        h('span', { text: name }),
        c.zdr === 'yes' ? h('span', { class: 'sp-badge is-zdr', text: tp('abonnements.badge_zdr') }) : null),
      h('span', { class: 'sp-dr-sub', text: accountPlanSubtitle(c) })),
    closeBtn),
  manualMsg,
  h('div', { class: 'sp-dr-controls' },
    arbitrationSelector(c, manualMsg, onReload)),
  keyDrawerSection(c, onReload),
  accessDrawerSection(c, onReload),
  consumptionDrawerSection(c),
  windowsSection(c, live),
  fillingHistoryBlock(c, view, live),
  cacheSection(c, all, manualMsg, onReload),
  h('div', { class: 'sp-dr-sec' },
    preferredToolSelector(c, all, manualMsg, onReload),
    all.find((x) => x.id === c.id) === c ? levelBoxes(c, view, manualMsg, onReload) : null),
  h('div', { class: 'sp-dr-sec' },
    h('div', { class: 'sp-dr-sec-h' }, h('span', { text: tp('abonnements.drawer_governance') })),
    accountMarks(c, manualMsg, onReload),
    billingTierChoice(c, all, manualMsg, onReload),
    attachment(c, all, onReload)),
  endSubscriptionSection(c, manualMsg, onClose, onReload),
  h('div', { class: 'sp-dr-foot' },
    machinesOf(c).length
      ? h('div', { class: 'cp-by' }, ...consumers, marker ? h('span', {
        class: 'faint',
        title: tp('machines.quota_reliability_at', { fiabilite: reliability(marker.reliability), quand: when(marker.measured_at) }),
        text: ` · ${tp('machines.measured', { ago: ago(marker.measured_at) })}`,
      }) : null)
      : h('div', { class: 'cp-by faint', text: tp('machines.account_unused') }),
    h('a', { class: 'sp-dr-usage-link', href: '/usage', text: tp('abonnements.drawer_open_usage') })));
}
