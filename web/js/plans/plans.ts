
import { $, api, clear, h } from '../core/core.ts';
import { unreadSentence } from '../core/unread-pure.ts';
import { bindDialog } from '../core/dialog.ts';
import { registerPoll } from '../core/poll.ts';
import { WEEK_MIN, SLICES_WEEK, tokensByProviderFromTotals, readPlansFolded, writePlansFolded, readFoldedGroups, writeFoldedGroups, accountLiveUsage, ribbonGroupSummary, providerHasMeter, ribbonDisplayName, ribbonTierLabel, ribbonAccounts, ribbonKeepsAccount, bareLocalEntry, bareUnmeasuredEntry, orderProvidersByImportance } from './plan-metering.ts';
import { mergeAccountDetails } from './subscription-models-pure.ts';
import { renderLevelsPanel } from './levels-panel.ts';
import { collapseLevelsExpansion, resetLevelsExpansion } from './levels-panel.ts';
import { levelsPanelPath } from './levels-panel-pure.ts';
import { currentAppLanguage, tp } from '../i18n/i18n-pure.js';
import { ribbonOverflowState, stableSnapshot } from './account-quota-pure.ts';
import { UI_ENTRY_KEYS, chevronSvg, compactDue, entryKey, tagLabel } from './plans-shared.ts';
import { buildProviderModel } from './plans-model-pure.ts';
import { renderCard, renderGroupHead } from './plans-tiles.ts';
import { positionPopover, renderDetailPopover } from './plans-popover.ts';

export type PopoverEntry = import('./plans-model-pure.ts').PopoverEntry;
export type QuotaHistory = import('./plan-metering.ts').QuotaHistory;
export type SubscriptionAccount = import('./account-quota-pure.ts').SubscriptionAccount;
export type LevelsView = import('./levels-cascade-pure.ts').LevelsView;
export type ForecastData = import('./quota-forecast-pure.ts').ForecastData;
export type QuotaWindow = import('../../../tests/front/types/api.js').QuotaWindow;

export type ModelSelection = {levels?: Record<string, unknown>, tool_accounts?: Array<{id?: number|null, manual_only?: boolean}>};

const POLL_MS = 60000;

let timer: ReturnType<typeof registerPoll> | null = null;
let histLast: QuotaHistory|null = null;
let actLast: Parameters<typeof tokensByProviderFromTotals>[0] = null;
let selLast: ModelSelection|null = null;
let forecastLast: ForecastData|null = null;
let accountsLast: SubscriptionAccount[]|null = null;
let detailAccountsLast: SubscriptionAccount[] = [];
let quotasUnread: readonly string[] = [];
let panelLast: LevelsView|null = null;
let panelFailed = false;
let levelsKind: import('./levels-panel-pure.ts').ProjectKind = 'none'; // Not remembered; reset at each open.
let panelKind: import('./levels-panel-pure.ts').ProjectKind = 'none';
let panelSeq = 0; // Sequence counter: drop late responses from superseded reads.
let openProvider: string|null = null;
let levelsOpen = false;
let folded = false;
let foldedGroups: Set<string> = new Set();
let wired = false;
let lastDraw: (() => void)|null = null;
let lastRibbonSnap: string|null = null;
let popCtrl: ReturnType<typeof bindDialog> | null = null;
let currentPop: HTMLElement | null = null;

function ensurePopCtrl(): ReturnType<typeof bindDialog> {
  if (popCtrl) return popCtrl;
  popCtrl = bindDialog({
    manageHidden: false,
    bindTriggerClick: false,
    outsideIgnore: '#forfaits',
    initialFocus: null,
    onEscape: () => (levelsOpen && currentPop ? collapseLevelsExpansion(currentPop) : false),
    onClose: ({ restoreFocus }) => {
      const hadProvider = openProvider;
      const hadLevels = levelsOpen;
      if (!hadProvider && !hadLevels) return;
      openProvider = null;
      levelsOpen = false;
      currentPop = null;
      resetLevelsExpansion();
      if (lastDraw) lastDraw();
      if (restoreFocus) {
        const target = hadProvider
          ? $(`#forfaits [data-provider="${hadProvider}"]`)
          : $('.pl-levels-btn', $('#forfaits') || document);
        if (target) target.focus({ preventScroll: true });
      }
    },
  });
  return popCtrl;
}

function syncRibbonPopover(pop: HTMLElement | null, anchor: HTMLElement | null) {
  if (pop) {
    currentPop = pop;
    const ctrl = ensurePopCtrl();
    if (ctrl.isOpen()) {
      ctrl.setPanel(pop);
      ctrl.setTrigger(anchor);
    } else {
      ctrl.open({ panel: pop, trigger: anchor, focus: false });
    }
    return;
  }
  currentPop = null;
  resetLevelsExpansion();
  if (popCtrl && popCtrl.isOpen()) popCtrl.close({ restoreFocus: false });
}

function displayName(c: SubscriptionAccount): string {
  return ribbonDisplayName(c, accountsLast || []);
}

function syncRibbonOverflow(wrap: HTMLElement, track: HTMLElement, btnL: HTMLButtonElement, btnR: HTMLButtonElement) {
  const s = ribbonOverflowState(track);
  wrap.dataset.overflowLeft = String(s.canScrollLeft);
  wrap.dataset.overflowRight = String(s.canScrollRight);
  btnL.disabled = !s.canScrollLeft; btnR.disabled = !s.canScrollRight;
}

function buildAccountNameMap(ordered: PopoverEntry[], accounts: SubscriptionAccount[]): Map<string | number, string> {
  // Keyed by provider and account id so a later same-provider entry never overwrites the first.
  const names = new Map();
  for (const i of ordered) {
    if (!names.has(i.provider)) names.set(i.provider, i.name);
    const id = i.cs && i.cs[0] && i.cs[0].id;
    if (id != null && !names.has(id)) names.set(id, i.name);
  }
  for (const c of accounts) {
    if (!c) continue;
    if (!names.has(c.provider)) names.set(c.provider, displayName(c));
    if (c.id != null && !names.has(c.id)) names.set(c.id, displayName(c));
  }
  return names;
}

function ribbonGroups(ordered: PopoverEntry[]) {
  const isPrimary = (i: PopoverEntry) => !i.suspended && !i.backup && !i.manualOnly;
  const tierItemsMap: Map<string, PopoverEntry[]> = new Map();
  for (const item of ordered) {
    if (!isPrimary(item)) continue;
    const t = item.billingTier || 'paid';
    tierItemsMap.set(t, [...(tierItemsMap.get(t) || []), item]);
  }
  return {
    showTierTags: tierItemsMap.size > 1,
    tierItemsMap,
    hasPrimary: ordered.some(isPrimary),
    hasNonManual: ordered.some((i) => !i.suspended && !i.manualOnly),
  };
}

function tierToggle(tier: string, tierItemsMap: Map<string, PopoverEntry[]>): (ev: Event) => void {
  return (ev) => {
    ev.stopPropagation();
    if (foldedGroups.has(tier)) foldedGroups.delete(tier);
    else foldedGroups.add(tier);
    writeFoldedGroups(globalThis.localStorage, foldedGroups);
    if (openProvider && foldedGroups.has(tier)) {
      const hidden = tierItemsMap.get(tier) || [];
      if (hidden.some((i) => entryKey(i) === openProvider)) openProvider = null;
    }
    lastRibbonSnap = null;
    drawRibbon();
  };
}

function appendRibbonCards(track: HTMLElement, ordered: PopoverEntry[], nowMs: number, groups: ReturnType<typeof ribbonGroups>): {anchor: HTMLElement|null, item: PopoverEntry|null} {
  const { showTierTags, tierItemsMap, hasPrimary, hasNonManual } = groups;
  let activeAnchor = null;
  let activeItem = null;
  let separatedBackup = false;
  let separatedManual = false;
  let currentTier = null;
  for (const item of ordered) {
    const inGroup = !item.suspended;
    const isPrimaryTierItem = inGroup && !item.backup && !item.manualOnly;
    if (showTierTags && isPrimaryTierItem) {
      const tier = item.billingTier || 'paid';
      if (tier !== currentTier) {
        if (currentTier !== null) track.appendChild(h('div', { class: 'pl-sep', 'aria-hidden': 'true' }));
        currentTier = tier;
        const tItems = tierItemsMap.get(tier) || [];
        track.appendChild(renderGroupHead({
          tier,
          label: ribbonTierLabel(tier),
          summary: ribbonGroupSummary(tItems),
          collapsed: foldedGroups.has(tier),
          folded,
          onToggle: tierToggle(tier, tierItemsMap),
        }));
      }
      if (foldedGroups.has(tier)) continue;
    }
    if (inGroup && !item.manualOnly && item.backup && hasPrimary && !separatedBackup) {
      separatedBackup = true;
      track.appendChild(h('div', { class: 'pl-sep', 'aria-hidden': 'true' }));
      track.appendChild(h('span', { class: 'pl-group-tag', text: tp('forfaits.backup_tag') }));
    }
    if (inGroup && item.manualOnly && hasNonManual && !separatedManual) {
      separatedManual = true;
      track.appendChild(h('div', { class: 'pl-sep', 'aria-hidden': 'true' }));
      track.appendChild(h('span', { class: 'pl-group-tag', text: tp('forfaits.manual_tag') }));
    }
    const key = entryKey(item);
    const expanded = openProvider === key;
    const onToggle = (ev: Event) => {
      ev.stopPropagation();
      openProvider = openProvider === key ? null : key;
      levelsOpen = false;
      if (openProvider) readPopoverDetails(); if (lastDraw) lastDraw();
    };
    const node = renderCard(item, expanded, onToggle, folded);
    if (expanded) {
      activeAnchor = node;
      activeItem = item;
    }
    track.appendChild(node);
  }
  return { anchor: activeAnchor, item: activeItem };
}

function ribbonBar(track: HTMLElement): {bar: HTMLElement, levelsBtn: HTMLElement|null} {
  // At 1440px cards overflow; scroll buttons and fade marks keep the tail reachable.
  const scrollBtn = (dir: 'left'|'right') => h('button', {
    class: `pl-scroll-btn ${dir}`, type: 'button', 'data-dir': dir,
    'aria-label': tp(dir === 'left' ? 'forfaits.scroll_left_aria' : 'forfaits.scroll_right_aria'),
    onclick: (ev: Event) => { ev.stopPropagation(); track.scrollBy({ left: track.clientWidth * .8 * (dir === 'left' ? -1 : 1), behavior: 'smooth' }); },
  }, chevronSvg(false));
  const btnL = scrollBtn('left'); const btnR = scrollBtn('right');
  const wrap = h('div', { class: 'pl-track-wrap' }, btnL, track, btnR);
  track.addEventListener('scroll', () => syncRibbonOverflow(wrap, track, btnL, btnR), { passive: true }); requestAnimationFrame(() => syncRibbonOverflow(wrap, track, btnL, btnR));

  const foldLabel = folded ? tp('forfaits.unfold') : tp('forfaits.fold');
  const foldBtn = h('button', {
    class: 'pl-fold-btn', type: 'button', 'aria-expanded': folded ? 'false' : 'true',
    'aria-label': foldLabel, title: foldLabel,
    onclick: (ev: Event) => { ev.stopPropagation(); folded = !folded; writePlansFolded(globalThis.localStorage, folded); if (lastDraw) lastDraw(); },
  }, chevronSvg(!folded));

  const levelsKnown = Object.keys((selLast && selLast.levels) || {}).length > 0;
  const levelsBtn = levelsKnown ? h('button', {
    class: 'pl-levels-btn', type: 'button', 'aria-haspopup': 'dialog',
    'aria-expanded': levelsOpen ? 'true' : 'false',
    'aria-label': tp('forfaits.levels_btn_aria'), title: tp('forfaits.levels_btn_aria'),
    onclick: (ev: Event) => { ev.stopPropagation(); openProvider = null; levelsOpen = !levelsOpen; if (levelsOpen) { levelsKind = 'none'; readLevelsPanel(); } if (lastDraw) lastDraw(); },
  }, tp('forfaits.levels_btn')) : null;

  return { bar: h('div', { class: 'pl-bar' }, wrap, levelsBtn, foldBtn), levelsBtn };
}

function renderRibbon(el: HTMLElement, ordered: PopoverEntry[], nowMs: number) {
  el.classList.add('pl-host');
  el.classList.toggle('is-folded', folded);
  const prevScroll = el.querySelector('.pl-track')?.scrollLeft; clear(el);
  const unreadNote = unreadSentence(quotasUnread);
  if (!ordered.length) {
    syncRibbonPopover(null, null);
    if (unreadNote) {
      el.appendChild(h('div', { class: 'error-line', role: 'status', text: unreadNote }));
      el.hidden = false;
    } else {
      el.hidden = true;
    }
    return;
  }

  const track = h('div', { class: 'pl-track', role: 'region', 'aria-label': tp('forfaits.ribbon_aria') });
  const active = appendRibbonCards(track, ordered, nowMs, ribbonGroups(ordered));
  const { bar, levelsBtn } = ribbonBar(track);
  el.appendChild(bar);
  if (unreadNote) el.appendChild(h('div', { class: 'error-line', role: 'status', text: unreadNote }));

  let popNode: HTMLElement|null = null;
  let popAnchor: HTMLElement|null = null;
  if (active.item) {
    popNode = renderDetailPopover(active.item, nowMs, () => {
      openProvider = null;
      if (lastDraw) lastDraw();
    });
    popAnchor = active.anchor;
    el.appendChild(popNode);
    requestAnimationFrame(() => positionPopover(popNode, el, active.anchor));
  } else if (levelsOpen && levelsBtn) {
    const kindRead = panelKind === levelsKind; // A view of another kind is never shown here.
    popNode = renderLevelsPanel(kindRead ? panelLast : null, buildAccountNameMap(ordered, accountsLast || []), () => {
      levelsOpen = false;
      if (lastDraw) lastDraw();
    }, kindRead && panelFailed, accountsLast || [], levelsKind, pickLevelsKind, readLevelsPanel);
    popAnchor = levelsBtn;
    el.appendChild(popNode);
    requestAnimationFrame(() => positionPopover(popNode, el, levelsBtn));
  }
  syncRibbonPopover(popNode, popAnchor);
  if (prevScroll != null) track.scrollLeft = prevScroll; el.hidden = false;
}

function wireInteractions() {
  if (wired) return;
  wired = true;
  window.addEventListener('odea:lang', () => { if (lastDraw) drawRibbon(); });
  globalThis.addEventListener('resize', () => {
    const host = $('#forfaits');
    const wrap = host && $('.pl-track-wrap', host);
    const track = host && $('.pl-track', host);
    const btnL = wrap && wrap.querySelector('[data-dir="left"]'); const btnR = wrap && wrap.querySelector('[data-dir="right"]');
    if (wrap && track && btnL && btnR) syncRibbonOverflow(wrap, track, btnL, btnR);
    if (!openProvider && !levelsOpen) return;
    const pop = host && $('.pl-pop', host);
    const anchor = host && (openProvider
      ? $(`[data-provider="${openProvider}"]`, host) : $('.pl-levels-btn', host));
    if (pop && anchor) positionPopover(pop, host, anchor);
  });
}

async function readLevelsPanel() {
  const kind = levelsKind;
  const seq = ++panelSeq;
  try {
    const view = await api('GET', levelsPanelPath(kind)); if (seq !== panelSeq) return;
    panelLast = view; panelKind = kind; panelFailed = false;
  } catch (e) {
    if (seq !== panelSeq) return;
    if (panelKind !== kind) { panelLast = null; panelKind = kind; }
    panelFailed = !panelLast;
  }
  if (levelsOpen && lastDraw) lastDraw();
}

function pickLevelsKind(kind: import('./levels-panel-pure.ts').ProjectKind) { levelsKind = kind; if (lastDraw) lastDraw(); readLevelsPanel(); }

async function refresh() {
  if (levelsOpen) readLevelsPanel();
  if (openProvider) readPopoverDetails();
  const [qRes, aRes, sRes, dRes] = await Promise.allSettled([
    api('GET', '/api/v3/ui/quotas'),
    // Plan metering covers the whole account: no space filter on totals.
    api('GET', '/api/v3/ui/quotas/token-history'),
    api('GET', '/api/v3/ui/model-selection'),
    api('GET', '/api/v3/ui/tool-accounts'),
  ]);
  if (qRes.status !== 'fulfilled') return;
  accountsLast = qRes.value.tool_accounts || [];
  quotasUnread = qRes.value.unread || [];
  if (aRes.status === 'fulfilled') actLast = aRes.value;
  if (sRes.status === 'fulfilled') selLast = sRes.value;
  if (dRes.status === 'fulfilled') detailAccountsLast = (dRes.value && (dRes.value.tool_accounts || dRes.value.items)) || [];
  drawRibbon();
}

async function readPopoverDetails() {
  const [hRes, fRes] = await Promise.allSettled([api('GET', `/api/v3/ui/quotas/history?since=${WEEK_MIN}`), api('GET', '/api/v3/ui/quotas/forecast')]);
  if (hRes.status === 'fulfilled') histLast = hRes.value; if (fRes.status === 'fulfilled') forecastLast = fRes.value;
  drawRibbon();
}

function drawRibbon() {
  const usage = tokensByProviderFromTotals(actLast, SLICES_WEEK);
  const manualOnlyIds: Set<number> = new Set(
    ((selLast && selLast.tool_accounts) || [])
      .filter((a) => a && a.manual_only === true)
      .flatMap((a) => (a.id != null ? [a.id] : [])),
  );
  const el = $('#forfaits');
  if (!el) return;
  const snap = stableSnapshot([accountsLast, histLast, actLast, selLast, forecastLast, detailAccountsLast, quotasUnread, folded, [...foldedGroups].sort(), openProvider, levelsOpen, levelsKind, panelKind, panelFailed, panelLast, currentAppLanguage()]);
  if (snap === lastRibbonSnap) return; lastRibbonSnap = snap;

  // Drop unbound orphan rows when a provider has a machine-bound account (#526).
  const mergedAccounts = ribbonAccounts(mergeAccountDetails(accountsLast, detailAccountsLast));
  const providers = new Map();
  for (const c of mergedAccounts) {
    if (!ribbonKeepsAccount(c)) continue;
    const groupKey = `${c.provider}:${c.id}`;
    const list = providers.get(groupKey) || [];
    list.push(c);
    providers.set(groupKey, list);
  }
  const nowMs = Date.now();
  // Refusal-only rows (out_of_credit) have no meter: never show a gauge (#910).
  const models: PopoverEntry[] = [...providers.values()].flatMap((cs) => {
    const item = (providerHasMeter(cs)
        ? buildProviderModel(cs, {
          hist: histLast, usage, manualOnlyIds, nowMs, forecast: forecastLast,
          name: displayName(cs[0]), dueShort: compactDue, windowTag: tagLabel,
        })
        : null)
      || bareLocalEntry(cs, displayName(cs[0]), manualOnlyIds)
      || bareUnmeasuredEntry(cs, displayName(cs[0]), manualOnlyIds);
    if (item) {
      const live = accountLiveUsage(cs, nowMs);
      const entry = (item as typeof item & Partial<typeof live>);
      if (live.usage24h) entry.usage24h = live.usage24h;
      if (live.usage7d) entry.usage7d = live.usage7d;
      if (live.retry) entry.retry = live.retry;
      UI_ENTRY_KEYS.set(item, cs[0].id == null ? cs[0].provider : `${cs[0].provider}:${cs[0].id}`);
      return [item];
    }
    return [];
  });
  const ordered = ((orderProvidersByImportance(models)) as PopoverEntry[]);
  if (openProvider && !ordered.some((m) => entryKey(m) === openProvider)) openProvider = null;

  lastDraw = () => renderRibbon(el, ordered, Date.now());
  lastDraw();

  const copy = $('#forfaits-conso');
  if (copy) {
    clear(copy);
    copy.hidden = true;
  }
}

export function refreshPlans() {
  return refresh();
}

// Poll every minute while visible; keep active across SSE.
export function startPlans() {
  folded = readPlansFolded(globalThis.localStorage);
  foldedGroups = readFoldedGroups(globalThis.localStorage);
  wireInteractions();
  if (timer) return;
  refresh();
  timer = registerPoll('plans', () => { refresh(); }, {
    intervalMs: POLL_MS,
    sse: 'keep',
    respectHidden: true,
  });
}
