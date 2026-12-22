/*
 * Odea v2 — the user's interface, plans.js:
 * the collapsible AI plan ribbon below the header navigation: one compact card per provider,
 * ordered by billing hierarchy (`Local -> Free -> Paid`, carrying the most 7-day token work
 * first within each tier, explicit backup and manual-only accounts after). Urgency is conveyed
 * by color, border emphasis and reset countdown rather than position, keeping every
 * subscription in a stable place.
 *
 * Tile and chip rendering live in `plans-tiles.js`; detail popovers and 7-day / daily SVG
 * curves live in `plans-popover.js`; shared formatters and keys live in `plans-shared.js`.
 *
 * Data: GET /api/v3/ui/quotas, GET /api/v3/activity/history and GET /api/v3/ui/model-selection
 * (for the manual-only flags), fetched in parallel every minute while the tab is visible;
 * GET /api/v3/ui/quotas/history and /forecast are read on demand, only while a detail
 * sheet is open. One button at the right of the ribbon opens the
 * "Levels" panel (levels-panel.js), whose own view is read only while it is open.
 *
 * Native ES module, no build tool; started by app.js on unlock (`showApp`), nothing at
 * module load.
 */

import { $, api, clear, h } from '../core/core.js';
import { bindDialog } from '../core/dialog.js';
import { registerPoll } from '../core/poll.js';
import { unfilteredPath } from '../core/context-filter-pure.js';
import { WEEK_MIN, SLICES_WEEK, tokensByProvider, readPlansFolded, writePlansFolded, readFoldedGroups, writeFoldedGroups, accountLiveUsage, ribbonGroupSummary, providerHasMeter, ribbonDisplayName, ribbonTierLabel, ribbonAccounts, ribbonKeepsAccount, bareLocalEntry, bareSuspendedEntry, bareUnmeasuredEntry, orderProvidersByImportance } from './plan-metering.js';
import { mergeAccountDetails } from './subscription-models-pure.js';
import { renderLevelsPanel } from './levels-panel.js';
import { collapseLevelsExpansion, resetLevelsExpansion } from './levels-panel.js';
import { levelsPanelPath } from './levels-panel-pure.js';
import { currentAppLanguage, tp } from '../i18n/i18n-pure.js';
import { ribbonOverflowState, stableSnapshot } from './account-quota-pure.js';
import { UI_ENTRY_KEYS, chevronSvg, compactDue, entryKey, tagLabel } from './plans-shared.js';
import { buildProviderModel } from './plans-model-pure.js';
import { renderCard, renderGroupHead } from './plans-tiles.js';
import { positionPopover, renderDetailPopover } from './plans-popover.js';

/** @typedef {import('./plans-model-pure.js').PopoverEntry} PopoverEntry */
/** @typedef {import('./plan-metering.js').QuotaHistory} QuotaHistory */
/** @typedef {import('./account-quota-pure.js').SubscriptionAccount} SubscriptionAccount */
/** @typedef {import('./levels-cascade-pure.js').LevelsView} LevelsView */
/** @typedef {import('./quota-forecast-pure.js').ForecastData} ForecastData */
/** @typedef {import('../../../tests/front/types/api.js').QuotaWindow} QuotaWindow */

/** @typedef {{levels?: Record<string, unknown>, tool_accounts?: Array<{id?: number|null, manual_only?: boolean}>}} ModelSelection */

const POLL_MS = 60000;

/** @type {ReturnType<typeof registerPoll> | null} */
let timer = null;
/** @type {QuotaHistory|null} */
let histLast = null;
/** @type {Parameters<typeof tokensByProvider>[0]} */
let actLast = null;
/** @type {ModelSelection|null} */
let selLast = null;
/** @type {ForecastData|null} */
let forecastLast = null;
/** @type {SubscriptionAccount[]|null} */
let accountsLast = null;
/** @type {SubscriptionAccount[]} */
let detailAccountsLast = [];
/** @type {LevelsView|null} */ let panelLast = null; // the last view of the levels panel
let panelFailed = false;  // its last read failed, and nothing was read before
/** @type {import('./levels-panel-pure.js').ProjectKind} */ let levelsKind = 'none'; // the kind the panel reads: not remembered, reset at each open
/** @type {import('./levels-panel-pure.js').ProjectKind} */ let panelKind = 'none'; // the kind the last view was read for
let panelSeq = 0; // the last read started: an older answer that arrives late is dropped
/** @type {string|null} */
let openProvider = null;
let levelsOpen = false;
let folded = false;
/** @type {Set<string>} */
let foldedGroups = new Set();
let wired = false;
/** @type {(() => void)|null} */
let lastDraw = null;
/** @type {string|null} */
let lastRibbonSnap = null;
/** @type {ReturnType<typeof bindDialog> | null} */
let popCtrl = null;
/** @type {HTMLElement | null} */
let currentPop = null;

/** @returns {ReturnType<typeof bindDialog>} */
function ensurePopCtrl() {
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

/**
 * @param {HTMLElement | null} pop
 * @param {HTMLElement | null} anchor
 */
function syncRibbonPopover(pop, anchor) {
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

/**
 * Display name for the header ribbon (delegates to the pure `ribbonDisplayName` helper).
 */
/**
 * @param {SubscriptionAccount} c
 * @returns {string}
 */
function displayName(c) {
  return ribbonDisplayName(c, accountsLast || []);
}

/**
 * Keeps the strip wrap's overflow marks (fade edges, scroll buttons) in step with its real scroll position.
 * @param {HTMLElement} wrap
 * @param {HTMLElement} track
 * @param {HTMLButtonElement} btnL
 * @param {HTMLButtonElement} btnR
 */
function syncRibbonOverflow(wrap, track, btnL, btnR) {
  const s = ribbonOverflowState(track);
  wrap.dataset.overflowLeft = String(s.canScrollLeft);
  wrap.dataset.overflowRight = String(s.canScrollRight);
  btnL.disabled = !s.canScrollLeft; btnR.disabled = !s.canScrollRight;
}

/**
 * @param {PopoverEntry[]} ordered
 * @returns {Map<string | number, string>}
 */
function buildAccountNameMap(ordered) {
  // Keyed by provider, and by account id when known, so several accounts of one provider
  // keep their own ribbon names; a later same-provider entry never overwrites the first.
  const names = new Map();
  for (const i of ordered) {
    if (!names.has(i.provider)) names.set(i.provider, i.name);
    const id = i.cs && i.cs[0] && i.cs[0].id;
    if (id != null && !names.has(id)) names.set(id, i.name);
  }
  return names;
}

/**
 * The tier and group marks of the strip: the primary tiers present and the providers of each
 * tier. Every active (non-suspended) account counts, measured or not; suspended ones stay
 * outside, last. Backup and manual-only accounts are never in a tier.
 * @param {PopoverEntry[]} ordered
 */
function ribbonGroups(ordered) {
  const isPrimary = (/** @type {PopoverEntry} */ i) => !i.suspended && !i.backup && !i.manualOnly;
  /** @type {Map<string, PopoverEntry[]>} */
  const tierItemsMap = new Map();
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

/**
 * The click handler of a tier head: folds or unfolds the tier's providers.
 * @param {string} tier
 * @param {Map<string, PopoverEntry[]>} tierItemsMap
 * @returns {(ev: Event) => void}
 */
function tierToggle(tier, tierItemsMap) {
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

/**
 * Appends the cards of the strip, with the tier heads and the backup and manual-only
 * separators, and returns the card of the open provider with its entry.
 * @param {HTMLElement} track
 * @param {PopoverEntry[]} ordered
 * @param {number} nowMs
 * @param {ReturnType<typeof ribbonGroups>} groups
 * @returns {{anchor: HTMLElement|null, item: PopoverEntry|null}}
 */
function appendRibbonCards(track, ordered, nowMs, groups) {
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
          summary: ribbonGroupSummary(tItems, nowMs),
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
    const onToggle = (/** @type {Event} */ ev) => {
      ev.stopPropagation();
      openProvider = openProvider === key ? null : key;
      levelsOpen = false;
      if (openProvider) readPopoverDetails(); if (lastDraw) lastDraw();
    };
    // Every kind of entry — metered, unmetered, local, suspended — is the same card and
    // opens the same popover (#911).
    const node = renderCard(item, expanded, onToggle, folded);
    if (expanded) {
      activeAnchor = node;
      activeItem = item;
    }
    track.appendChild(node);
  }
  return { anchor: activeAnchor, item: activeItem };
}

/**
 * The bar above the strip: the strip between its scroll buttons, the levels button and the
 * fold button.
 * @param {HTMLElement} track
 * @returns {{bar: HTMLElement, levelsBtn: HTMLElement|null}}
 */
function ribbonBar(track) {
  // Discreet scroll buttons around the strip: at 1440px the cards overflow, these (and the fade marks) keep the tail reachable.
  /** @param {'left'|'right'} dir */
  const scrollBtn = (dir) => h('button', {
    class: `pl-scroll-btn ${dir}`, type: 'button', 'data-dir': dir,
    'aria-label': tp(dir === 'left' ? 'forfaits.scroll_left_aria' : 'forfaits.scroll_right_aria'),
    onclick: (/** @type {Event} */ ev) => { ev.stopPropagation(); track.scrollBy({ left: track.clientWidth * .8 * (dir === 'left' ? -1 : 1), behavior: 'smooth' }); },
  }, chevronSvg(false));
  const btnL = scrollBtn('left'); const btnR = scrollBtn('right');
  const wrap = h('div', { class: 'pl-track-wrap' }, btnL, track, btnR);
  track.addEventListener('scroll', () => syncRibbonOverflow(wrap, track, btnL, btnR), { passive: true }); requestAnimationFrame(() => syncRibbonOverflow(wrap, track, btnL, btnR));

  const foldLabel = folded ? tp('forfaits.unfold') : tp('forfaits.fold');
  const foldBtn = h('button', {
    class: 'pl-fold-btn', type: 'button', 'aria-expanded': folded ? 'false' : 'true',
    'aria-label': foldLabel, title: foldLabel,
    onclick: (/** @type {Event} */ ev) => { ev.stopPropagation(); folded = !folded; writePlansFolded(globalThis.localStorage, folded); if (lastDraw) lastDraw(); },
  }, chevronSvg(!folded));

  // The "Intelligence levels" summary button (hidden without the arbitration view — nothing invented).
  const levelsKnown = Object.keys((selLast && selLast.levels) || {}).length > 0;
  const levelsBtn = levelsKnown ? h('button', {
    class: 'pl-levels-btn', type: 'button', 'aria-haspopup': 'dialog',
    'aria-expanded': levelsOpen ? 'true' : 'false',
    'aria-label': tp('forfaits.levels_btn_aria'), title: tp('forfaits.levels_btn_aria'),
    onclick: (/** @type {Event} */ ev) => { ev.stopPropagation(); openProvider = null; levelsOpen = !levelsOpen; if (levelsOpen) { levelsKind = 'none'; readLevelsPanel(); } if (lastDraw) lastDraw(); },
  }, tp('forfaits.levels_btn')) : null;

  return { bar: h('div', { class: 'pl-bar' }, wrap, levelsBtn, foldBtn), levelsBtn };
}

/**
 * Draws the ribbon of the providers into its host: the bar, the strip, and the open detail
 * sheet or the levels panel.
 * @param {HTMLElement} el
 * @param {PopoverEntry[]} ordered
 * @param {number} nowMs
 */
function renderRibbon(el, ordered, nowMs) {
  el.classList.add('pl-host');
  el.classList.toggle('is-folded', folded);
  const prevScroll = el.querySelector('.pl-track')?.scrollLeft; clear(el);
  if (!ordered.length) {
    syncRibbonPopover(null, null);
    el.hidden = true;
    return;
  }

  const track = h('div', { class: 'pl-track', role: 'region', 'aria-label': tp('forfaits.ribbon_aria') });
  const active = appendRibbonCards(track, ordered, nowMs, ribbonGroups(ordered));
  const { bar, levelsBtn } = ribbonBar(track);
  el.appendChild(bar);

  /** @type {HTMLElement|null} */
  let popNode = null;
  /** @type {HTMLElement|null} */
  let popAnchor = null;
  if (active.item) {
    popNode = renderDetailPopover(active.item, nowMs, () => {
      openProvider = null;
      if (lastDraw) lastDraw();
    });
    popAnchor = active.anchor;
    el.appendChild(popNode);
    requestAnimationFrame(() => positionPopover(popNode, el, active.anchor));
  } else if (levelsOpen && levelsBtn) {
    const kindRead = panelKind === levelsKind; // a view of another kind is never shown here
    popNode = renderLevelsPanel(kindRead ? panelLast : null, buildAccountNameMap(ordered), () => {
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

/** Wires the window-level listeners once. */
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

/**
 * Reads the levels panel of its kind; a failed read keeps the last view of that kind, a late one is dropped.
 */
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

/**
 * The switch chose a kind: its loading state shows at once, then its answer.
 * @param {import('./levels-panel-pure.js').ProjectKind} kind
 */
function pickLevelsKind(kind) { levelsKind = kind; if (lastDraw) lastDraw(); readLevelsPanel(); }

/** Reads the quotas, the activity and the model selection, then draws the ribbon. */
async function refresh() {
  if (levelsOpen) readLevelsPanel();
  if (openProvider) readPopoverDetails();
  const [qRes, aRes, sRes, dRes] = await Promise.allSettled([
    api('GET', '/api/v3/ui/quotas'),
    // Plan metering covers the whole account: never filtered.
    api('GET', unfilteredPath(`/api/v3/activity/history?since=${WEEK_MIN}&step=60`)),
    api('GET', '/api/v3/ui/model-selection'),
    api('GET', '/api/v3/ui/tool-accounts'),
  ]);
  if (qRes.status !== 'fulfilled') return;
  accountsLast = qRes.value.tool_accounts || [];
  if (aRes.status === 'fulfilled') actLast = aRes.value;
  if (sRes.status === 'fulfilled') selLast = sRes.value;
  if (dRes.status === 'fulfilled') detailAccountsLast = (dRes.value && (dRes.value.tool_accounts || dRes.value.items)) || [];
  drawRibbon();
}

/** Reads the history and forecasts the open sheet shows, on demand only. */
async function readPopoverDetails() {
  const [hRes, fRes] = await Promise.allSettled([api('GET', `/api/v3/ui/quotas/history?since=${WEEK_MIN}`), api('GET', '/api/v3/ui/quotas/forecast')]);
  if (hRes.status === 'fulfilled') histLast = hRes.value; if (fRes.status === 'fulfilled') forecastLast = fRes.value;
  drawRibbon();
}

/** Draws the ribbon from the last reads. */
function drawRibbon() {
  const usage = tokensByProvider(actLast, SLICES_WEEK);
  /** @type {Set<number>} */
  const manualOnlyIds = new Set(
    ((selLast && selLast.tool_accounts) || [])
      .filter((a) => a && a.manual_only === true)
      .flatMap((a) => (a.id != null ? [a.id] : [])),
  );
  const el = $('#forfaits');
  if (!el) return;
  const snap = stableSnapshot([accountsLast, histLast, actLast, selLast, forecastLast, detailAccountsLast, folded, [...foldedGroups].sort(), openProvider, levelsOpen, levelsKind, panelKind, panelFailed, panelLast, currentAppLanguage()]);
  if (snap === lastRibbonSnap) return; lastRibbonSnap = snap;

  // Unbound orphan rows of a provider with a real machine-bound account are dropped first
  // (#526, same rule as the Subscriptions screen), so their stale windows never feed a tile.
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
  // No quota window: live local readiness when local, struck-through when suspended, else
  // the sober entry of a connected account nothing measures. A provider whose rows all come
  // from refusals (`out_of_credit`, #910) has no meter: it never gets a gauge nor a window,
  // only the sober entry, with its next try while a backoff runs.
  /** @type {PopoverEntry[]} */
  const models = [...providers.values()].flatMap((cs) => {
    const item = (providerHasMeter(cs)
        ? buildProviderModel(cs, {
          hist: histLast, usage, manualOnlyIds, nowMs, forecast: forecastLast,
          name: displayName(cs[0]), dueShort: compactDue, windowTag: tagLabel,
        })
        : null)
      || bareLocalEntry(cs, displayName(cs[0]), manualOnlyIds)
      || bareSuspendedEntry(cs, displayName(cs[0]))
      || bareUnmeasuredEntry(cs, displayName(cs[0]), manualOnlyIds);
    if (item) {
      const live = accountLiveUsage(cs, nowMs);
      const entry = /** @type {typeof item & Partial<typeof live>} */ (item);
      if (live.usage24h) entry.usage24h = live.usage24h;
      if (live.usage7d) entry.usage7d = live.usage7d;
      if (live.retry) entry.retry = live.retry;
      UI_ENTRY_KEYS.set(item, cs[0].id == null ? cs[0].provider : `${cs[0].provider}:${cs[0].id}`);
      return [item];
    }
    return [];
  });
  const ordered = /** @type {PopoverEntry[]} */ (orderProvidersByImportance(models));
  // A provider left without a sheet (nothing measures it anymore, or it is struck through
  // without a window) closes the open one: there would be nothing to show.
  if (openProvider && !ordered.some((m) => entryKey(m) === openProvider)) openProvider = null;

  lastDraw = () => renderRibbon(el, ordered, Date.now());
  lastDraw();

  const copy = $('#forfaits-conso');
  if (copy) {
    clear(copy);
    copy.hidden = true;
  }
}

/** Triggers an immediate refresh of the header quota ribbon (e.g. after toggling manual-only). */
export function refreshPlans() {
  return refresh();
}

/**
 * Started by app.js on unlock (`showApp`): reads the device's persisted fold preference,
 * wires dismiss handlers, performs the first read, then refreshes every minute while visible.
 */
/** Starts the ribbon: reads the fold state, wires the listeners, then polls. */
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
