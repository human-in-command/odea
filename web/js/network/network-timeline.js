/*
 * Odea v2 — the user's interface, network-timeline.js:
 * replayable bottom time strip of the Network view: slice histogram, optional token bars,
 * pointer scrubbing, keyboard slider navigation, and animated replay playback timer.
 *
 * Leaf helper module: never imports `network.js`, `network-scene.js` or sibling
 * `network-*.js` modules.
 */

import { tp } from '../i18n/i18n-pure.js';
import { formatShortDay, formatShortDayTime } from '../core/formats-pure.js';
import { ageS, appendAll, clear, fmtHM, h, now, parse } from '../core/core.js';
import { t as tr } from '../i18n/i18n.js';
import {
  cutBound, cutOfPoint, sliceStart, sinceWindow, sinceRecent, barLevel, readingStep,
  replayByStroke, timelineSeries, tokensTitle, tokensBySlice, heatAt, liveHeat,
  recency, recencyAt, liveliness,
} from './network-pure.js';
import { kTokens } from '../activity/activity-pure.js';

/**
 * The elements of the timeline strip, built by `createTimeline`.
 * @typedef {{ bouton: HTMLElement, debut: HTMLElement, barres: HTMLElement, tokens: HTMLElement, trace: HTMLElement, curseur: HTMLElement, rail: HTMLElement, fin: HTMLElement, note: HTMLElement, el: HTMLElement }} TimelineParts
 */

/** @type {number|null} */
let replayRun = null;   // replayed slice; null: live
/** @type {any} */
let reading = null;     // playback timer (an interval handle)
/** @type {TimelineParts} */
const timeline = /** @type {TimelineParts} */ (/** @type {unknown} */ ({}));    // its elements

let cityTexts = false;

/** The city replays the work too: its replay says so. */
export function setCityTexts(/** @type {boolean} */ city) { cityTexts = city; }

/** The replayed slice (null: live), read by the scene and panels. */
export function replayCut() { return replayRun; }
/** Whether the animated replay is running. */
export function replayPlaying() { return reading !== null; }

export function resetReplay() { replayRun = null; }

export function boundReplay(/** @type {any} */ buckets) {
  replayRun = cutBound(replayRun, buckets);
  return replayRun;
}

/**
 * The label of a slice: its time (3 h, 24 h), day and time (7 days), the day (30 days, since
 * forever; taken at noon, safe at time changes).
 */
function sliceLabel(/** @type {any} */ w, /** @type {any} */ i) {
  const since = sinceWindow(w, now());
  if (!Number.isFinite(since)) return '';
  const startValue = sliceStart(since, w.bucket_min, i);
  if (w.bucket_min >= 1440) return formatShortDay(new Date(startValue + 720 * 60000));
  const end = new Date(startValue + w.bucket_min * 60000);
  const start = w.bucket_min >= 240 ? formatShortDayTime(new Date(startValue)) : fmtHM.format(new Date(startValue));
  return `${start} – ${fmtHM.format(end)}`;
}

/** The start of slice `i`, in the period format. */
export function momentLabel(/** @type {any} */ w, /** @type {any} */ i) {
  const since = sinceWindow(w, now());
  if (!Number.isFinite(since)) return '';
  const startValue = sliceStart(since, w.bucket_min, i);
  if (w.bucket_min >= 1440) return formatShortDay(new Date(startValue + 720 * 60000));
  return w.bucket_min >= 240 ? formatShortDayTime(new Date(startValue)) : fmtHM.format(new Date(startValue));
}

function startLabel(/** @type {any} */ w) { return momentLabel(w, 0); }

export function sliceText(/** @type {any} */ w) {
  return w.bucket_min >= 1440 ? tp('net.one_day') : w.bucket_min >= 60 ? `${w.bucket_min / 60} h` : `${w.bucket_min} min`;
}

export function createTimeline(/** @type {any} */ ctx) {
  timeline.bouton = h('button', { class: 'ov-reading', type: 'button', 'aria-label': tp('net.replay_period'),
    onclick: () => toggleReading(ctx) }, h('span', { class: 'icon', 'aria-hidden': 'true' }));
  timeline.debut = h('span', { class: 'ov-f-start' });
  timeline.barres = h('div', { class: 'ov-bars', 'aria-hidden': 'true' });
  timeline.tokens = h('div', { class: 'ov-tokens', 'aria-hidden': 'true', hidden: true });
  timeline.trace = h('i', { class: 'ov-f-trace' });
  timeline.curseur = h('s', { class: 'ov-f-cursor' });
  timeline.rail = h('div', { class: 'ov-rail', role: 'slider', tabindex: '0',
    'aria-label': tp('net.replay_instant'), 'aria-valuemin': '0' },
    timeline.barres, timeline.tokens, timeline.trace, timeline.curseur);
  timeline.fin = h('button', { class: 'ov-f-end', type: 'button', text: tr('net.now'),
    title: tp('net.back_live'), onclick: () => { stopReading(ctx); setReplay(null, ctx); } });
  timeline.note = h('div', { class: 'ov-f-note', hidden: true });
  timeline.el = h('div', { class: 'ov-timeline', id: 'ov-frise', role: 'group', 'aria-label': tp('net.timeline_aria') },
    timeline.note, timeline.bouton, timeline.debut, timeline.rail, timeline.fin);

  // one step per image at most, and none when the slice stays
  let asked = 0, waiting = false;
  const toPoint = (/** @type {PointerEvent} */ ev) => {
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
  timeline.rail.addEventListener('pointerdown', (/** @type {any} */ ev) => {
    stopReading(ctx);
    timeline.rail.setPointerCapture(ev.pointerId);
    toPoint(ev);
  });
  timeline.rail.addEventListener('pointermove', (/** @type {any} */ ev) => {
    if (timeline.rail.hasPointerCapture(ev.pointerId)) toPoint(ev);
  });
  timeline.rail.addEventListener('keydown', (/** @type {any} */ ev) => {
    const w = ctx.filteredWindow();
    if (!w) return;
    const end = w.buckets - 1;
    const here = replayRun === null ? end : replayRun;
    const target = /** @type {Record<string, number>} */ ({ ArrowLeft: here - 1, ArrowDown: here - 1, ArrowRight: here + 1, ArrowUp: here + 1,
      Home: 0, End: end })[ev.key];
    if (target === undefined) return;
    ev.preventDefault();
    stopReading(ctx);
    setReplay(cutBound(target, w.buckets), ctx);
  });
  return timeline.el;
}

/** The bars and labels of the period. */
export function renderTimeline(/** @type {any} */ w, /** @type {any} */ read, /** @type {any} */ periodLabel) {
  if (!timeline.el) return;
  // the server total series (all threads), like the counters.
  const seriesEntry = timelineSeries(w);
  const max = Math.max(0, ...seriesEntry);
  appendAll(clear(timeline.barres), seriesEntry.map((/** @type {any} */ n) => h('u', {
    class: `n${barLevel(n, max)}`,
    style: `height:${n && max ? Math.max(12, Math.round((n / max) * 100)) : 0}%` })));
  const tokens = read ? tokensBySlice(read.hist, w, now()) : [];
  const tmax = Math.max(0, ...tokens);
  timeline.tokens.hidden = !tmax;
  appendAll(clear(timeline.tokens), tmax ? tokens.map((n) => h('u', {
    class: `n${barLevel(n, tmax)}`,
    style: `height:${n ? Math.max(12, Math.round((n / tmax) * 100)) : 0}%` })) : []);
  timeline.debut.textContent = startLabel(w);
  timeline.rail.setAttribute('aria-valuemax', String(Math.max(0, w.buckets - 1)));
  const tokensLine = tokensTitle(tmax ? kTokens(tokens.reduce((a, b) => a + b, 0)) : '', read && read.tronquee);
  timeline.el.title = tp('net.timeline_tip', { periode: periodLabel(), tranche: sliceText(w) })
    + (cityTexts ? tp('net.timeline_tip_city') : replayByStroke(w.threads)
      ? tp('net.timeline_tip_edges')
      : tp('net.timeline_tip_threads'))
    + (tokensLine ? `\n${tokensLine}` : '');
  updateTimeline(w);
}

/** The cursor, note and button according to the replayed slice. */
function updateTimeline(/** @type {any} */ w) {
  if (!timeline.el || !w) return;
  const end = w.buckets - 1;
  const here = replayRun === null ? end : replayRun;
  const part = w.buckets ? (here + 1) / w.buckets : 1;
  timeline.trace.style.width = `${part * 100}%`;
  timeline.curseur.style.left = `${part * 100}%`;
  timeline.el.classList.toggle('replay', replayRun !== null);
  for (const bars of [timeline.barres, timeline.tokens]) {
    bars.querySelectorAll('u').forEach((/** @type {any} */ u, /** @type {any} */ i) => u.classList.toggle('after', replayRun !== null && i > replayRun));
  }
  const label = replayRun === null ? tp('net.now') : sliceLabel(w, replayRun);
  timeline.rail.setAttribute('aria-valuenow', String(here));
  timeline.rail.setAttribute('aria-valuetext', label);
  timeline.note.hidden = replayRun === null;
  if (replayRun !== null) {
    appendAll(clear(timeline.note), [h('b', { text: label }), cityTexts ? tp('net.replay_note_city') : replayByStroke(w.threads)
      ? tp('net.replay_note_edges')
      : tp('net.replay_note_threads')]);
  }
  timeline.bouton.classList.toggle('on', reading !== null);
  timeline.bouton.setAttribute('aria-label', reading !== null ? tp('net.pause_replay') : tp('net.replay_period'));
  timeline.bouton.title = reading !== null ? tp('net.pause_short') : tp('net.replay_period');
}

/**
 * Replays slice `cut` (null: live): the scene repaints, without rereading the server or
 * moving nodes. The rule also holds for the Sessions drawer: an ended one alive at the slice
 * comes back there.
 */
function setReplay(/** @type {any} */ cut, /** @type {any} */ ctx) {
  replayRun = cut;
  const w = ctx.filteredWindow();
  updateTimeline(w);
  ctx.onReplayChange(w);
}

export function stopReading(/** @type {any} */ ctx) {
  if (reading === null) return;
  clearInterval(reading);
  reading = null;
  updateTimeline(ctx.filteredWindow());
}

function toggleReading(/** @type {any} */ ctx) {
  if (reading !== null) { stopReading(ctx); return; }
  const w = ctx.filteredWindow();
  if (!w || w.buckets < 2) return;
  reading = setInterval(() => {
    const ww = ctx.filteredWindow();
    if (!ww || !ctx.isNetworkActive()) { stopReading(ctx); return; }
    const next = cutBound(/** @type {number} */ (replayRun) + 1, ww.buckets);
    if (next === null) { stopReading(ctx); setReplay(null, ctx); return; }
    setReplay(next, ctx);
  }, readingStep(w.buckets));
  setReplay(replayRun === null ? 0 : replayRun, ctx);
}

// -- liveliness and temperature (live or at the replayed slice) ----------------------------

const TEMP_TAU_MIN = 20;

export function temperature(/** @type {any} */ t, /** @type {any} */ w) {
  if (!t || !t.series || !w || !w.bucket_min) return 0;
  if (replayRun !== null) return heatAt(t.series, replayRun, w.bucket_min, TEMP_TAU_MIN);
  const ms = (/** @type {any} */ iso) => { const d = parse(iso); return d ? d.getTime() : null; };
  const thr = w.thresholds || {};
  return liveHeat(t.series, w, now(), TEMP_TAU_MIN, {
    recents: t.recent || 0,
    recentsMin: thr.recent_min != null ? thr.recent_min : 10,
    derniereMs: ms(t.last_activity_at),
    instants: (t.last3 || []).map((/** @type {any} */ m) => ms(m.created_at)),
    recente: w.recent && Array.isArray(t.recent_series)
      ? { since: sinceRecent(now()), bucket_min: w.recent.bucket_min,
          series: t.recent_series } : null,
  });
}

export function temperatureSerie(/** @type {any} */ series, /** @type {any} */ w) {
  if (!series || !w || !w.bucket_min) return 0;
  if (replayRun !== null) return heatAt(series, replayRun, w.bucket_min, TEMP_TAU_MIN);
  return liveHeat(series, w, now(), TEMP_TAU_MIN);
}

export function computeThreadLiveliness(/** @type {any} */ t, /** @type {any} */ w, /** @type {any} */ fallbackThr) {
  if (!t) return 0;
  const thr = (w && w.thresholds) || fallbackThr || {};
  const act = thr.thread_active_min != null ? thr.thread_active_min : 10;
  const idle = thr.thread_idle_min != null ? thr.thread_idle_min : 60;
  const age = ageS(t.last_activity_at);
  const rec = replayRun !== null && w
    ? recencyAt(t.series, replayRun, w.bucket_min, act, idle)
    : recency(age === null ? null : age / 60, act, idle);
  return liveliness(rec, temperature(t, w));
}
