
import { currentAppLanguage, tp } from '../i18n/i18n-pure.ts';
import { timelineRenderSigs } from './network-panel-diff-pure.ts';
import { formatShortDay, formatShortDayTime } from '../core/formats-pure.ts';
import { ageS, appendAll, clear, fmtHM, h, now, parse } from '../core/core.ts';
import { t as tr } from '../i18n/i18n.ts';
import {
  cutBound, cutOfPoint, sliceStart, sinceWindow, sinceRecent, barLevel, readingStep,
  replayByStroke, timelineSeries, tokensTitle, tokensBySlice, heatAt, liveHeat,
  recency, recencyAt, liveliness,
} from './network-pure.ts';
import { kTokens } from '../activity/activity-pure.ts';
import type { UiOverviewThread, UiOverviewThresholds, UiOverviewWindow } from '../../../tests/front/types/api.generated.js';
import type { TokensHistory } from './network-strip-pure.ts';

type UiWindow = UiOverviewWindow;
type UiThread = UiOverviewThread;

interface TimelineParts {
  btn: HTMLElement;
  start: HTMLElement;
  barres: HTMLElement;
  tokens: HTMLElement;
  trace: HTMLElement;
  curseur: HTMLElement;
  rail: HTMLElement;
  fin: HTMLElement;
  note: HTMLElement;
  el: HTMLElement;
}

export interface TimelineCtx {
  filteredWindow: () => UiWindow | null | undefined;
  onReplayChange: (w: UiWindow | null | undefined) => void;
  isNetworkActive: () => boolean;
}

let replayRun: number | null = null;
let reading: number | null = null;
const timeline = {} as TimelineParts;

let shownCtx: TimelineCtx | null = null;

let cityTexts = false;

export function setCityTexts(city: boolean) { cityTexts = city; }

export function replayCut() { return replayRun; }
export function replayPlaying() { return reading !== null; }

export function resetReplay() {
  replayRun = null;
}

export function boundReplay(buckets: number): number | null {
  replayRun = cutBound(replayRun, buckets);
  return replayRun;
}

// Sample daily slices at noon to stay invariant across DST transitions.
function sliceLabel(w: UiWindow, i: number): string {
  const since = sinceWindow(w, now());
  if (!Number.isFinite(since)) return '';
  const startValue = sliceStart(since, w.bucket_min, i);
  if (w.bucket_min >= 1440) return formatShortDay(new Date(startValue + 720 * 60000));
  const end = new Date(startValue + w.bucket_min * 60000);
  const start = w.bucket_min >= 240 ? formatShortDayTime(new Date(startValue)) : fmtHM.format(new Date(startValue));
  return `${start} – ${fmtHM.format(end)}`;
}

export function momentLabel(w: UiWindow, i: number): string {
  const since = sinceWindow(w, now());
  if (!Number.isFinite(since)) return '';
  const startValue = sliceStart(since, w.bucket_min, i);
  if (w.bucket_min >= 1440) return formatShortDay(new Date(startValue + 720 * 60000));
  return w.bucket_min >= 240 ? formatShortDayTime(new Date(startValue)) : fmtHM.format(new Date(startValue));
}

function startLabel(w: UiWindow): string { return momentLabel(w, 0); }

export function sliceText(w: UiWindow): string {
  return w.bucket_min >= 1440 ? tp('net.one_day') : w.bucket_min >= 60 ? `${w.bucket_min / 60} h` : `${w.bucket_min} min`;
}

export function createTimeline(ctx: TimelineCtx): HTMLElement {
  shownCtx = ctx;
  timeline.btn = h('button', { class: 'ov-reading', type: 'button', 'aria-label': tp('net.replay_period'),
    onclick: () => toggleReading(ctx) }, h('span', { class: 'icon', 'aria-hidden': 'true' }));
  timeline.start = h('span', { class: 'ov-f-start' });
  timeline.barres = h('div', { class: 'ov-bars', 'aria-hidden': 'true' });
  timeline.tokens = h('div', { class: 'ov-tokens', 'aria-hidden': 'true', hidden: true });
  timeline.trace = h('i', { class: 'ov-f-trace' });
  timeline.curseur = h('s', { class: 'ov-f-cursor' });
  timeline.note = h('div', { class: 'ov-f-note', hidden: true, onpointerdown: (ev: Event) => ev.stopPropagation() });
  timeline.rail = h('div', { class: 'ov-rail', role: 'slider', tabindex: '0',
    'aria-label': tp('net.replay_instant'), 'aria-valuemin': '0' },
    timeline.barres, timeline.tokens, timeline.trace, timeline.curseur, timeline.note);
  timeline.fin = h('button', { class: 'ov-f-end', type: 'button', text: tr('net.now'),
    title: tp('net.back_live'), onclick: () => { stopReading(ctx); setReplay(null, ctx); } });
  timeline.el = h('div', { class: 'ov-timeline', id: 'ov-frise', role: 'group', 'aria-label': tp('net.timeline_aria') },
    timeline.btn, timeline.start, timeline.rail, timeline.fin);

  // Coalesce pointer scrub to at most one layout step per animation frame.
  let asked = 0, waiting = false;
  const toPoint = (ev: PointerEvent) => {
    asked = ev.clientX;
    if (waiting) return;
    waiting = true;
    requestAnimationFrame(() => {
      waiting = false;
      const w = ctx.filteredWindow();
      if (!w) return;
      const r = timeline.rail.getBoundingClientRect();
      const cut = cutBound(cutOfPoint((asked - r.left) / (r.width || 1), w.buckets), w.buckets);
      if (cut !== replayCut()) setReplay(cut, ctx);
    });
  };
  timeline.rail.addEventListener('pointerdown', (ev) => {
    stopReading(ctx);
    timeline.rail.setPointerCapture(ev.pointerId);
    toPoint(ev);
  });
  timeline.rail.addEventListener('pointermove', (ev) => {
    if (timeline.rail.hasPointerCapture(ev.pointerId)) toPoint(ev);
  });
  timeline.rail.addEventListener('keydown', (ev) => {
    const w = ctx.filteredWindow();
    if (!w) return;
    const end = w.buckets - 1;
    const here = replayRun === null ? end : replayRun;
    const steps = new Map<string, number>([['ArrowLeft', here - 1], ['ArrowDown', here - 1], ['ArrowRight', here + 1], ['ArrowUp', here + 1],
      ['Home', 0], ['End', end]]);
    const target = steps.get(ev.key);
    if (target === undefined) return;
    ev.preventDefault();
    stopReading(ctx);
    setReplay(cutBound(target, w.buckets), ctx);
  });
  return timeline.el;
}

export function renderTimeline(
  w: UiWindow,
  read: { hist: TokensHistory | null | undefined; truncated?: boolean } | null | undefined,
  periodLabel: () => string,
) {
  if (!timeline.el) return;
  const seriesEntry = timelineSeries(w);
  const max = Math.max(0, ...seriesEntry);
  const tokens = read ? tokensBySlice(read.hist, w, now()) : [];
  const tmax = Math.max(0, ...tokens);
  const start = startLabel(w);
  const tokensLine = tokensTitle(tmax ? kTokens(tokens.reduce((a, b) => a + b, 0)) : '', !!(read && read.truncated));
  const title = tp('net.timeline_tip', { periode: periodLabel(), tranche: sliceText(w) })
    + (cityTexts ? tp('net.timeline_tip_city') : replayByStroke(w.threads)
      ? tp('net.timeline_tip_edges')
      : tp('net.timeline_tip_threads'))
    + (tokensLine ? `\n${tokensLine}` : '');
  const { barresSig, tokensSig, metaSig } = timelineRenderSigs({
    series: seriesEntry,
    tokens,
    tmax,
    startLabel: start,
    buckets: w.buckets,
    title,
  });
  if (!timeline.barres.dataset || timeline.barres.dataset.renderSig !== barresSig) {
    if (timeline.barres.dataset) timeline.barres.dataset.renderSig = barresSig;
    appendAll(clear(timeline.barres), seriesEntry.map((n: number) => h('u', {
      class: `n${barLevel(n, max)}`,
      style: `height:${n && max ? Math.max(12, Math.round((n / max) * 100)) : 0}%` })));
  }
  if (!timeline.tokens.dataset || timeline.tokens.dataset.renderSig !== tokensSig) {
    if (timeline.tokens.dataset) timeline.tokens.dataset.renderSig = tokensSig;
    if (timeline.tokens.hidden !== !tmax) timeline.tokens.hidden = !tmax;
    appendAll(clear(timeline.tokens), tmax ? tokens.map((n) => h('u', {
      class: `n${barLevel(n, tmax)}`,
      style: `height:${n ? Math.max(12, Math.round((n / tmax) * 100)) : 0}%` })) : []);
  }
  if (!timeline.el.dataset || timeline.el.dataset.metaSig !== metaSig) {
    if (timeline.el.dataset) timeline.el.dataset.metaSig = metaSig;
    if (timeline.start.textContent !== start) timeline.start.textContent = start;
    timeline.rail.setAttribute('aria-valuemax', String(Math.max(0, w.buckets - 1)));
    if (timeline.el.title !== title) timeline.el.title = title;
  }
  updateTimeline(w, `${barresSig}|${tokensSig}`);
}

function updateTimeline(w: UiWindow | null | undefined, barsSig = '') {
  if (!timeline.el || !w) return;
  const end = w.buckets - 1;
  const here = replayRun === null ? end : replayRun;
  const part = w.buckets ? (here + 1) / w.buckets : 1;
  const label = replayRun === null ? tp('net.now') : sliceLabel(w, replayRun);
  const byStroke = replayByStroke(w.threads);
  const updSig = `${currentAppLanguage()}|${replayRun}|${w.buckets}|${label}|${reading !== null}|${cityTexts}|${byStroke}|${barsSig}`;
  if (timeline.el.dataset && timeline.el.dataset.updSig === updSig) return;
  if (timeline.el.dataset) timeline.el.dataset.updSig = updSig;
  timeline.el.classList.toggle('replay', replayRun !== null);
  for (const bars of [timeline.barres, timeline.tokens]) {
    bars.querySelectorAll('u').forEach((u, i) => u.classList.toggle('after', replayRun !== null && i > replayRun));
  }
  timeline.trace.style.width = `${part * 100}%`;
  timeline.curseur.style.left = `${part * 100}%`;
  timeline.rail.setAttribute('aria-valuenow', String(here));
  timeline.rail.setAttribute('aria-valuetext', label);
  timeline.note.hidden = replayRun === null;
  if (replayRun !== null) {
    timeline.note.textContent = label;
    timeline.note.style.left = `${part * 100}%`;
    timeline.note.title = cityTexts ? tp('net.replay_note_city') : byStroke
      ? tp('net.replay_note_edges')
      : tp('net.replay_note_threads');
  }
  timeline.btn.classList.toggle('on', reading !== null);
  timeline.btn.setAttribute('aria-label', reading !== null ? tp('net.pause_replay') : tp('net.replay_period'));
  timeline.btn.title = reading !== null ? tp('net.pause_short') : tp('net.replay_period');
}

function setReplay(cut: number | null, ctx: TimelineCtx) {
  replayRun = cut;
  const w = ctx.filteredWindow();
  updateTimeline(w);
  ctx.onReplayChange(w);
}

export function stopReading(ctx: TimelineCtx) {
  if (reading === null) return;
  clearInterval(reading);
  reading = null;
  updateTimeline(ctx.filteredWindow());
}

export function backToNow() {
  if (!shownCtx || replayRun === null) return;
  stopReading(shownCtx);
  setReplay(null, shownCtx);
}

function toggleReading(ctx: TimelineCtx) {
  if (reading !== null) { stopReading(ctx); return; }
  const w = ctx.filteredWindow();
  if (!w || w.buckets < 2) return;
  reading = setInterval(() => {
    const ww = ctx.filteredWindow();
    if (!ww || !ctx.isNetworkActive()) { stopReading(ctx); return; }
    const next = cutBound((replayRun ?? 0) + 1, ww.buckets);
    if (next === null) { stopReading(ctx); setReplay(null, ctx); return; }
    setReplay(next, ctx);
  }, readingStep(w.buckets));
  setReplay(replayRun === null ? 0 : replayRun, ctx);
}

const TEMP_TAU_MIN = 20;

export function temperature(t: Partial<UiThread> | null | undefined, w: Partial<UiWindow> | null | undefined): number {
  if (!t || !t.series || !w || !w.bucket_min) return 0;
  if (replayRun !== null) return heatAt(t.series, replayRun, w.bucket_min, TEMP_TAU_MIN);
  const ms = (iso: string | null | undefined) => { const d = parse(iso); return d ? d.getTime() : null; };
  const thr: Partial<UiOverviewThresholds> = w.thresholds || {};
  return liveHeat(t.series, w as Parameters<typeof liveHeat>[1], now(), TEMP_TAU_MIN, {
    recents: t.recent || 0,
    recentsMin: thr.recent_min != null ? thr.recent_min : 10,
    lastMs: ms(t.last_activity_at),
    // Map undated messages to NaN so liveHeat drops them while keeping total count.
    instants: (t.last3 || []).map((m) => ms(m.created_at) ?? NaN),
    recente: w.recent && Array.isArray(t.recent_series)
      ? { since: sinceRecent(now()), bucket_min: w.recent.bucket_min,
          series: t.recent_series } : null,
  });
}

export function computeThreadLiveliness(
  t: Partial<UiThread> | null | undefined,
  w: Partial<UiWindow> | null | undefined,
  fallbackThr: Partial<UiOverviewThresholds> | null | undefined,
): number {
  if (!t) return 0;
  const thr: Partial<UiOverviewThresholds> = (w && w.thresholds) || fallbackThr || {};
  const act = thr.thread_active_min != null ? thr.thread_active_min : 10;
  const idle = thr.thread_idle_min != null ? thr.thread_idle_min : 60;
  const age = ageS(t.last_activity_at);
  const rec = replayRun !== null && w
    ? recencyAt(t.series, replayRun, w.bucket_min!, act, idle)
    : recency(age === null ? null : age / 60, act, idle);
  return liveliness(rec, temperature(t, w));
}
