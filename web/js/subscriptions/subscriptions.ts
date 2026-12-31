export type Reply<R extends keyof import('../../../tests/front/types/api.generated.js').Routes> = import('../../../tests/front/types/api.generated.js').Reply<R>;
import { errorStatus } from '../core/core-pure.ts';

export type SubAccount = import('./subscriptions-drawer.ts').SubAccount;
export type PoolView = import('./subscriptions-drawer.ts').PoolView;
export type PanelView = import('../../../tests/front/types/api.generated.js').ToolaccountsLevelsPanelJSON;
export type QuotaTelemetryAccount = import('./subscriptions-view-pure.ts').QuotaTelemetryAccount;
export type Matrix = ReturnType<typeof import('../plans/subscription-models-pure.ts').levelMatrix>;
export type LaunchLine = ReturnType<typeof import('../plans/levels-panel-pure.ts').launchLines>[number];

import { $, ago, api, clear, errorBox, h, parse, span, when } from '../core/core.ts';
import { stamp } from '../shell/state.ts';
import { currentAppLanguage, tp } from '../i18n/i18n-pure.ts';
import { unreadSentence } from '../core/unread-pure.ts';
import { formatInteger } from '../core/formats-pure.ts';
import {
  accountArbitrationMode,
  orderSubscriptionAccounts,
  QUOTA_WINDOW_KEYS,
  stableSnapshot,
} from '../plans/account-quota-pure.ts';
import { isLocalAccount, quotaUnmeasured, shownAccounts, subscriptionsSubtitle } from '../machines/machines-pure.ts';
import { awaitsToolConfirmation } from '../plans/account-quota-pure.ts';
import { accountLiveUsage, compactTokens, isUnmeasuredConnected, quotaDisplay, scopeLabel } from '../plans/plan-metering.ts';
import { handoffLines, launchLines } from '../plans/levels-panel-pure.ts';
import {
  levelMatrix,
  mergeAccountDetails,
  subscriptionCardId,
  subscriptionShortName,
} from '../plans/subscription-models-pure.ts';
import { missedTick } from '../core/core-pure.ts';
import { toolIcon } from '../machines/tool-icons.ts';
import {
  SUBS_INACTIVE_OPEN_KEY,
  SUBS_MATRIX_OPEN_KEY,
  accountHealthBadges,
  accountIconKey,
  accountPlanSubtitle,
  accountPrimaryQuota,
  duplicateMergeSuggestions,
  groupSubscriptionSections,
  mergeQuotaTelemetry,
  noMeterRestLine,
  readBoolPref,
  resolveNextLaunchAccount,
  usageSparklineModel,
  writeBoolPref,
} from './subscriptions-view-pure.ts';
import { accountPools, asLevelsView, localStatusBlock, renderAccountDrawer } from './subscriptions-drawer.ts';
import { isMultiQuota, quotaGaugeBlocks } from './subscriptions-quota-rows.ts';
import { accessCardBadges } from './machine-access.ts';
import { consumptionCardBlock } from './key-consumption.ts';
import { addKeyBlock } from './managed-key.ts';
import {
  readSubscriptionSettings,
  renderSubscriptionSettingsBlock,
  resetSubscriptionSettingsDraft,
  restoreSettingsFocus,
  subscriptionSettingsSnapshot,
} from './subscription-settings.ts';
import { refreshPlans } from '../plans/plans.ts';

const SVG_NS = 'http://www.w3.org/2000/svg';
const WINDOW: Record<string, string> = QUOTA_WINDOW_KEYS;
const TILE_WINDOW: Record<string, string> = {
  '5h': 'machines.window_5h_cap', week: 'machines.week_cap', cycle: 'machines.cycle_cap',
  day: 'machines.window_day_cap', jour: 'machines.window_day_cap',
};

let lastSubsSnap: string | null = null;
let subsMounted = false;
let selectedAccountId: number | null = null;
let matrixOpen = readBoolPref(globalThis.localStorage, SUBS_MATRIX_OPEN_KEY, false);
let inactiveOpen = readBoolPref(globalThis.localStorage, SUBS_INACTIVE_OPEN_KEY, false);
let lastState: {el: HTMLElement, accounts: SubAccount[], view: PanelView | null, unread: string[]} | null = null;
let wiredEsc = false;

const cardName = (c: SubAccount, all: SubAccount[]): string => subscriptionShortName(c, all);

function dueDate(iso: string|null|undefined): string|null {
  const d = parse(iso);
  if (!d) return null;
  const s = (d.getTime() - Date.now()) / 1000;
  return s > 0 ? tp('machines.due_in', { duree: span(s) }) : tp('machines.past_reset', { ago: ago(iso) });
}

function sparklineSvg(paths: {flat: boolean, dLine: string, dArea: string} | null | undefined, tone: string = 'default') {
  if (!paths) return null;
  const svg = document.createElementNS(SVG_NS, 'svg');
  svg.setAttribute('viewBox', '0 0 100 22');
  svg.setAttribute('class', `sp-spark-svg is-${tone}${paths.flat ? ' is-flat' : ''}`);
  svg.setAttribute('aria-hidden', 'true');
  if (paths.dArea) {
    const area = document.createElementNS(SVG_NS, 'path');
    area.setAttribute('d', paths.dArea);
    area.setAttribute('class', 'sp-spark-area');
    svg.appendChild(area);
  }
  const line = document.createElementNS(SVG_NS, 'path');
  line.setAttribute('d', paths.dLine);
  line.setAttribute('class', 'sp-spark-line');
  svg.appendChild(line);
  return svg;
}

function modeBadge(c: SubAccount) {
  const mode = accountArbitrationMode(c);
  const key = mode === 'suspended' ? 'abonnements.arb_suspended'
    : mode === 'manual' ? 'abonnements.arb_manual' : 'abonnements.arb_auto';
  return h('span', { class: `sp-mode-pill is-${mode}`, text: tp(key) });
}

function restingGaugeBlock(c: SubAccount, primaryInfo: PoolView, live: ReturnType<typeof accountLiveUsage>) {
  const local = isLocalAccount(c);
  const unmeasured = quotaUnmeasured(c);
  if (local) return localStatusBlock(c);
  // Refusal-only accounts have no meter (#910): never guess a gauge.
  const noMeter = noMeterRestLine(c);
  if (noMeter) {
    const title = awaitsToolConfirmation(c) ? tp('forfaits.tool_unconfirmed_tip') : null;
    return h('div', { class: 'cp-unmeasured sp-card-unm', title, text: noMeter.text });
  }
  if (isMultiQuota(c)) return h('div', { class: 'sp-card-quotas' }, quotaGaugeBlocks(c));
  if (primaryInfo.primary) {
    const q = primaryInfo.primary;
    const d = quotaDisplay(q, { style: 'full' });
    const amount = q.unit === 'amount';
    const wKey = TILE_WINDOW[q.window] || WINDOW[q.window];
    const wName = wKey ? tp(wKey) : q.window;
    const scopeTxt = primaryInfo.primaryGroup && primaryInfo.primaryGroup.scope
      ? scopeLabel(primaryInfo.primaryGroup.scope) : '';
    const due = q.resets_at ? dueDate(q.resets_at) : null;
    const label = [scopeTxt, wName, due].filter(Boolean).join(' · ');
    return h('div', { class: `sp-card-gauge is-${primaryInfo.tier}` },
      h('div', { class: 'sp-cg-top' },
        h('span', { class: 'sp-cg-lbl', text: label }),
        h('b', { class: 'sp-cg-val', text: d.main })),
      amount ? null : h('div', { class: 'sp-cg-bar', 'aria-hidden': 'true' },
        h('i', { style: `width:${Math.max(0, Math.min(100, primaryInfo.pct ?? 0))}%` })));
  }
  if (unmeasured) {
    const u24 = live.usage24h;
    if (u24?.unreadable) return h('div', { class: 'cp-unmeasured sp-card-unm', text: tp('unread.value') });
    const has24 = !!(u24 && ((u24.tokens || 0) > 0 || (u24.requests || 0) > 0));
    if (has24) {
      return h('div', { class: 'sp-card-gauge is-activity' },
        h('div', { class: 'sp-cg-top' },
          h('span', { class: 'sp-cg-lbl', text: tp('abonnements.usage_24h_activity', { req: formatInteger(u24.requests || 0) }) }),
          h('b', { class: 'sp-cg-val', text: compactTokens(u24.tokens || 0) })),
        h('div', { class: 'sp-cg-bar', 'aria-hidden': 'true' },
          h('i', { style: 'width:42%' })));
    }
    if (!isUnmeasuredConnected(c)) {
      return h('div', { class: 'cp-unmeasured sp-card-unm', title: tp('forfaits.unconnected_tip'), text: tp('forfaits.unconnected_tag') });
    }
    return h('div', { class: 'cp-unmeasured sp-card-unm', title: tp('machines.quota_unmeasured_tip'), text: tp('machines.quota_unmeasured') });
  }
  return h('div', { class: 'cp-unmeasured sp-card-unm', text: tp('abonnements.badge_read_err') });
}

function restingCard(c: SubAccount, all: SubAccount[], view: PanelView | null, { isLocalRow = false, onSelect }: { isLocalRow?: boolean, onSelect?: (id: number) => void } = {}) {
  const nowMs = Date.now();
  const selected = selectedAccountId === c.id;
  const nextAccount = resolveNextLaunchAccount(all, asLevelsView(view));
  const isNext = !!(nextAccount && nextAccount.id === c.id);
  const primaryInfo = accountPools(c);
  const live = accountLiveUsage(c, nowMs);
  const badges = accountHealthBadges(c, nowMs, primaryInfo as Parameters<typeof accountHealthBadges>[2]);
  const spark = usageSparklineModel(c, asLevelsView(view));
  const name = cardName(c, all);
  const hasErr = badges.some((b) => b.kind === 'err' || b.kind === 'warn' || b.kind === 'retry');
  const unconnected = quotaUnmeasured(c) && !isUnmeasuredConnected(c);
  const sparkTone = primaryInfo.tier === 'haut' ? 'bad'
    : primaryInfo.tier === 'moyen' ? 'warn'
      : isLocalAccount(c) || (quotaUnmeasured(c) && !unconnected && !awaitsToolConfirmation(c)) ? 'live' : 'accent';

  const card = h('button', {
    id: subscriptionCardId(c.id),
    type: 'button',
    class: `card cp sp-card${isLocalRow ? ' is-local-row' : ''}${selected ? ' is-selected' : ''}${c.suspended === true ? ' is-suspended' : ''}${hasErr ? ' has-alert' : ''}`,
    dataset: isNext ? { nextLaunch: 'true' } : undefined,
    'aria-pressed': selected ? 'true' : 'false',
    'aria-label': `${name} — ${tp('abonnements.drawer_aria', { compte: name })}`,
    onclick: () => onSelect?.(c.id),
  },
  h('div', { class: 'sp-card-head' },
    h('span', { class: 'sp-card-icon', 'aria-hidden': 'true' }, toolIcon(accountIconKey(c))),
    h('div', { class: 'sp-card-titles' },
      h('div', { class: 'sp-card-name-row' },
        h('b', { class: 'cp-name', text: name }),
        modeBadge(c)),
      h('span', { class: 'sp-card-plan', text: accountPlanSubtitle(c) }))),
  h('div', { class: 'sp-card-badges' },
    badges.map((b) => h('span', { class: `sp-badge is-${b.kind}`, title: b.title || null, text: b.text }))),
  accessCardBadges(c),
  restingGaugeBlock(c, primaryInfo, live),
  consumptionCardBlock(c),
  h('div', { class: 'sp-card-spark' },
    h('div', { class: 'sp-spark-meta' },
      h('span', { class: 'sp-spark-lbl', text: spark.label }),
      h('span', { class: `sp-spark-val${spark.idle ? ' is-idle' : ''}`, text: spark.summary })),
    sparklineSvg(spark.paths, sparkTone)));
  return card;
}

function levelSummaryTable(accounts: SubAccount[], view: PanelView | null, onPickAccount: (id: number) => void) {
  if (!view || !Array.isArray(view.models)) return null;
  const matrix = levelMatrix(accounts, view.models, view.choices || [], view.level_slots);
  if (!matrix.columns.length) return null;
  const activeCount = matrix.columns.filter((c) => !c.suspended && !c.manualOnly).length;
  const colStatus = (col: Matrix['columns'][number]) => (col.suspended
    ? { tag: tp('forfaits.suspended_tag'), cls: 'is-suspended' }
    : col.manualOnly
      ? { tag: tp('forfaits.manual_tag'), cls: 'is-manual' }
      : null);
  const colStateClass = (col: Matrix['columns'][number]) => (col.suspended
    ? ' is-suspended is-inactive'
    : col.manualOnly ? ' is-manual is-inactive' : '');
  const pick = (cardId: string) => {
    const match = accounts.find((a) => subscriptionCardId(a.id) === cardId);
    if (match) onPickAccount(match.id);
    const target = document.getElementById(cardId);
    if (target) {
      const reduced = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
      target.scrollIntoView({ behavior: reduced ? 'auto' : 'smooth', block: 'nearest' });
    }
  };
  const colBtn = (col: Matrix['columns'][number]) => {
    const titleText = col.displayLabel || col.label;
    const st = colStatus(col);
    const gotoLabel = tp('abonnements.matrix_goto', { nom: titleText });
    const ariaLabel = st ? `${titleText} (${st.tag}) — ${gotoLabel}` : gotoLabel;
    const b = h('button', {
      type: 'button',
      class: `sp-matrix-head-btn${colStateClass(col)}`,
      title: ariaLabel,
      'aria-label': ariaLabel,
    },
    h('span', { class: 'sp-matrix-col-name', text: titleText }),
    st ? h('span', { class: `sp-matrix-badge ${st.cls}`, text: st.tag }) : null);
    b.addEventListener('click', () => pick(col.cardId));
    return b;
  };
  const cellBtn = (cell: Matrix['rows'][number]['cells'][number], col: Matrix['columns'][number], row: Matrix['rows'][number]) => {
    const detail = cell.empty ? tp('abonnements.no_model') : cell.text;
    const st = colStatus(col);
    const colDesc = st ? `${col.label} (${st.tag})` : col.label;
    const label = `${colDesc} · ${row.label}: ${detail} — ${tp('abonnements.matrix_goto', { nom: col.label })}`;
    const b = h('button', {
      type: 'button',
      class: `sp-matrix-cell-btn${cell.empty ? ' is-empty' : ''}${cell.own ? ' is-own' : ''}${colStateClass(col)}`,
      title: tp('abonnements.matrix_goto', { nom: col.label }),
      'aria-label': label,
      text: cell.text,
    });
    b.addEventListener('click', () => pick(cell.cardId));
    return b;
  };

  const toggleHint = h('span', { class: 'sp-matrix-hint', text: tp(matrixOpen ? 'abonnements.matrix_toggle_close' : 'abonnements.matrix_toggle_open') });
  return h('details', {
    class: 'card sp-matrix sp-matrix-fold',
    open: matrixOpen,
    ontoggle: (ev: Event) => {
      matrixOpen = (ev.currentTarget as HTMLDetailsElement).open;
      writeBoolPref(globalThis.localStorage, SUBS_MATRIX_OPEN_KEY, matrixOpen);
      toggleHint.textContent = tp(matrixOpen ? 'abonnements.matrix_toggle_close' : 'abonnements.matrix_toggle_open');
    },
  },
  h('summary', { class: 'sp-matrix-sum' },
    h('span', { class: 'sp-matrix-sum-l' },
      h('b', { text: tp('abonnements.matrix_title') }),
      h('span', { class: 'sp-badge', text: tp('abonnements.matrix_summary_active', { n: activeCount }) })),
    toggleHint),
  h('div', { class: 'sp-matrix-scroll sp-matrix-wrap' },
    h('table', { class: 'sp-matrix-table' },
      h('thead', null,
        h('tr', null,
          h('th', { scope: 'col', class: 'sp-matrix-lv-h', text: tp('abonnements.matrix_level') }),
          matrix.columns.map((col) => h('th', { scope: 'col', class: `sp-matrix-col${colStateClass(col)}` }, colBtn(col))))),
      h('tbody', null,
        matrix.rows.map((row) => h('tr', null,
          h('th', { scope: 'row', class: 'sp-matrix-lv', text: row.label }),
          row.cells.map((cell, i) => {
            const col = matrix.columns[i];
            return h('td', { class: `sp-matrix-cell${cell.empty ? ' is-empty' : ''}${colStateClass(col)}` },
              cellBtn(cell, col, row));
          })))))));
}

function nextLaunch(accounts: SubAccount[], view: PanelView | null) {
  const next = resolveNextLaunchAccount(accounts, asLevelsView(view));
  return next
    ? h('p', { class: 'sp-next', title: tp('abonnements.next_tip') }, tp('abonnements.next'), h('b', { text: cardName(next, accounts) })) : null;
}

function recent(view: PanelView | null, open: boolean) {
  if (!view) return null;
  const row = (l: LaunchLine) => h(l.href ? 'a' : 'div', { class: 'lv-row', href: l.href },
    h('time', { datetime: l.at, text: when(l.at) }),
    h('span', { class: 'lv-who', text: l.name }),
    h('span', { class: 'lv-what' }, h('span', { class: l.warn ? 'warn' : null, text: l.how }), ' · ',
      l.from ? `${l.from} → ` : null, h('b', { text: l.model })));
  const list = (title: string, lines: LaunchLine[]) => h('section', { class: 'lv-list' }, h('h3', { class: 'lv-title', text: title }),
    lines.length ? lines.map(row) : h('p', { class: 'lv-empty', text: tp('levels.list_empty') }));
  return h('details', { class: 'card sp-recent', open }, h('summary', { text: tp('abonnements.recent') }),
    h('div', { class: 'lv-two' }, list(tp('levels.launches'), launchLines(asLevelsView(view))), list(tp('levels.handoffs'), handoffLines(asLevelsView(view)))));
}

function sectionBlock(titleKey: string, items: SubAccount[], all: SubAccount[], view: PanelView | null, { isLocal = false, onSelect }: { isLocal?: boolean, onSelect?: (id: number) => void } = {}) {
  if (!items.length) return null;
  return h('section', { class: 'sp-section' },
    h('div', { class: 'sp-sec-hdr' },
      h('span', { text: tp(titleKey) }),
      h('i', { text: String(items.length) })),
    h('div', { class: isLocal ? 'sp-local-list' : 'sp-cards-grid' },
      items.map((c) => restingCard(c, all, view, { isLocalRow: isLocal, onSelect }))));
}

function inactiveSection(items: SubAccount[], all: SubAccount[], view: PanelView | null, onSelect: (id: number) => void) {
  if (!items.length) return null;
  return h('details', {
    class: 'card sp-inactive-fold',
    open: inactiveOpen,
    ontoggle: (ev: Event) => {
      inactiveOpen = (ev.currentTarget as HTMLDetailsElement).open;
      writeBoolPref(globalThis.localStorage, SUBS_INACTIVE_OPEN_KEY, inactiveOpen);
    },
  },
  h('summary', { class: 'sp-inactive-sum' },
    h('span', { class: 'sp-inactive-l' },
      h('b', { text: `${tp('abonnements.sec_inactive')} · ${items.length}` }),
      ...items.map((c) => h('span', {
        class: `sp-badge${c.suspended === true ? ' is-err is-struck' : ''}`,
        text: `${cardName(c, all)} · ${tp(c.suspended === true ? 'forfaits.suspended_tag' : 'forfaits.manual_tag')}`,
      }))),
    h('span', { class: 'sp-matrix-hint', text: tp('abonnements.drawer_hint') })),
  h('div', { class: 'sp-cards-grid sp-inactive-grid' },
    items.map((c) => restingCard(c, all, view, { onSelect }))));
}

function wireEscape() {
  if (wiredEsc) return;
  wiredEsc = true;
  document.addEventListener('keydown', (ev) => {
    if (ev.key === 'Escape' && selectedAccountId != null && $('#view-abonnements')?.classList.contains('on')) {
      selectedAccountId = null;
      if (lastState) drawSubscriptions(lastState.el, lastState.accounts, lastState.view, lastState.unread);
    }
  });
}

function duplicateSuggestionsBanner(accounts: SubAccount[], onReload: () => Promise<void>) {
  const suggestions = duplicateMergeSuggestions(accounts);
  if (!suggestions.length) return null;
  const msg = h('div', { class: 'inv-msg', role: 'status' });
  const rows = suggestions.map((s) => {
    const btn = h('button', {
      class: 'btn small sp-dup-btn',
      type: 'button',
      text: tp('abonnements.dup_merge_btn'),
    });
    btn.addEventListener('click', async () => {
      btn.disabled = true;
      clear(msg);
      try {
        await (api('POST', `/api/v3/ui/tool-accounts/${s.source.id}/attach`, { to: s.target.id }) as Promise<Reply<'POST /api/v3/ui/tool-accounts/{account_id}/attach'>>);
        await onReload();
      } catch (e) {
        btn.disabled = false;
        if (errorStatus(e) !== 401) msg.appendChild(errorBox(e));
      }
    });
    return h('div', { class: 'sp-dup-row' },
      h('span', { text: tp('abonnements.dup_item', { source: s.sourceLabel, target: s.targetLabel, window: s.windowLabel }) }),
      btn);
  });
  return h('section', { class: 'card sp-dup-banner', role: 'region', 'aria-label': tp('abonnements.dup_banner_title') },
    h('div', { class: 'sp-dup-hdr', text: tp('abonnements.dup_banner_title') }),
    rows,
    msg);
}

function drawSubscriptions(el: HTMLElement, accounts: SubAccount[], view: PanelView | null, unread: string[] = []) {
  lastState = { el, accounts, view, unread };
  if (selectedAccountId != null && !accounts.some((c) => c.id === selectedAccountId)) {
    selectedAccountId = null;
  }
  const selectedAccount = selectedAccountId != null ? accounts.find((c) => c.id === selectedAccountId) : null;
  const matrixScroll = (el.querySelector('.sp-matrix-wrap') as HTMLElement | null)?.scrollLeft;
  const unfolded = !!$('.sp-recent[open]', el);
  const sections = (groupSubscriptionSections(accounts) as {local: SubAccount[], free: SubAccount[], paid: SubAccount[], inactive: SubAccount[]});

  const onSelect = (id: number) => {
    selectedAccountId = selectedAccountId === id ? null : id;
    lastSubsSnap = null;
    drawSubscriptions(el, accounts, view, unread);
  };
  const onPickAccount = (id: number) => {
    selectedAccountId = id;
    lastSubsSnap = null;
    drawSubscriptions(el, accounts, view, unread);
  };
  const onClose = () => {
    selectedAccountId = null;
    lastSubsSnap = null;
    drawSubscriptions(el, accounts, view, unread);
  };

  const mainPane = h('div', { class: 'sp-main-pane' },
    renderSubscriptionSettingsBlock(),
    addKeyBlock(async (id) => {
      selectedAccountId = id;
      await loadSubscriptions();
    }),
    duplicateSuggestionsBanner(accounts, () => loadSubscriptions()),
    accounts.length ? [
      sectionBlock('abonnements.sec_local', sections.local, accounts, view, { isLocal: true, onSelect }),
      sectionBlock('abonnements.sec_free', sections.free, accounts, view, { onSelect }),
      sectionBlock('abonnements.sec_paid', sections.paid, accounts, view, { onSelect }),
      inactiveSection(sections.inactive, accounts, view, onSelect),
    ] : h('div', { class: 'empty', text: tp('abonnements.none') }),
    recent(view, unfolded));

  const drawer = selectedAccount
    ? renderAccountDrawer({ account: selectedAccount, all: accounts, view, onClose, onReload: () => loadSubscriptions() })
    : null;

  const unreadNote = unreadSentence(unread);
  el.replaceChildren(h('div', { class: 'machines-page sp-page' },
    h('div', { class: 'machines-title' },
      h('div', null, h('h1', { text: tp('nav.abonnements') }),
        h('p', { text: subscriptionsSubtitle({
          comptes: accounts.length,
          fournisseurs: new Set(accounts.map((c) => c.provider)).size,
        }) }),
        nextLaunch(accounts, view)),
      h('span', { class: 'machines-update', text: stamp() })),
    unreadNote ? h('div', { class: 'error-line', role: 'status', text: unreadNote }) : null,
    levelSummaryTable(accounts, view, onPickAccount),
    h('div', { class: `sp-workspace${drawer ? ' has-drawer' : ''}` }, mainPane, drawer)));
  restoreSettingsFocus();

  const wrap = (el.querySelector('.sp-matrix-wrap') as HTMLElement | null);
  if (wrap && matrixScroll != null) wrap.scrollLeft = matrixScroll;
}

export async function loadSubscriptions(opts?: import('../core/core-pure.ts').ReadOptions, entering = false) {
  if (entering) resetSubscriptionSettingsDraft();
  wireEscape();
  const el = ($('#view-abonnements') as HTMLElement);
  let data: import('../../../tests/front/types/api.generated.js').Apiv3MachinesOverviewResponse;
  let view: PanelView | null;
  let details: import('../../../tests/front/types/api.generated.js').ToolaccountsListUIToolAccountsResponseJSON | null;
  let quotas: import('../../../tests/front/types/api.generated.js').UiQuotasResponse | null;
  try {
    [data, view, details, quotas] = await Promise.all([
      (api('GET', '/api/v3/machines', undefined, opts) as Promise<Reply<'GET /api/v3/machines'>>),
      (api('GET', '/api/v3/ui/model-selection/panel', undefined, opts) as Promise<Reply<'GET /api/v3/ui/model-selection/panel'>>).catch((e) => { if (missedTick(e)) throw e; return null; }),
      (api('GET', '/api/v3/ui/tool-accounts', undefined, opts) as Promise<Reply<'GET /api/v3/ui/tool-accounts'>>).catch((e) => { if (missedTick(e)) throw e; return null; }),
      (api('GET', '/api/v3/ui/quotas', undefined, opts) as Promise<Reply<'GET /api/v3/ui/quotas'>>).catch((e) => { if (missedTick(e)) throw e; return null; }),
      readSubscriptionSettings(opts),
    ]);
  } catch (e) {
    if (missedTick(e)) return;
    if (errorStatus(e) !== 401) clear(el).appendChild(errorBox(e));
    return;
  }
  // contains(null) is false, so activeElement is guaranteed non-null when busy is true.
  const busy = el.contains(document.activeElement) && (document.activeElement as Element).matches('select, input, textarea');
  if (opts && busy) return;
  const detailAccounts = (details && (details.tool_accounts || details.items)) || [];
  const quotaAccounts = (((quotas && quotas.tool_accounts) || []) as QuotaTelemetryAccount[]);
  const mergedAccounts = mergeQuotaTelemetry(
    // Wire tool_accounts lack merged installation fields until mergeAccountDetails runs.
    mergeAccountDetails(((data.tool_accounts as unknown) as import('../plans/account-quota-pure.ts').SubscriptionAccount[]),
      ((detailAccounts as unknown) as import('../plans/account-quota-pure.ts').SubscriptionAccount[])),
    quotaAccounts,
  );
  const accounts = (orderSubscriptionAccounts(shownAccounts(mergedAccounts)) as SubAccount[]);
  const unread = [...new Set([...(data.unread || []), ...(view?.unread || []), ...(quotas?.unread || [])])];
  const snap = stableSnapshot({
    accounts,
    view,
    unread,
    selectedAccountId,
    matrixOpen,
    inactiveOpen,
    settings: subscriptionSettingsSnapshot(),
    lang: currentAppLanguage(),
  });
  if (opts && subsMounted && snap === lastSubsSnap) return;
  drawSubscriptions(el, accounts, view, unread);
  await refreshPlans();
  lastSubsSnap = snap;
  subsMounted = true;
}
