/*
 * Odea v2 — the user's interface, auto-answers.js:
 * the minimal screen of automatic answers in "For You": the threshold button at the top, with
 * the global figures in its panel; the time a card leaves; and "I'll answer", which takes a card
 * so no automatic answer leaves. The display follows the server only: a click waits for the
 * answer before it shows anything new. Rules live in `auto-answers-pure.js`.
 *
 * Imports `for-you-shared.js` for the shared state; never imports `for-you.js`. Refreshes go
 * through `ptState.callbacks.refreshForYou`, wired by for-you.js.
 */

import { $, $$, api, clear, errorBox, fmtHM, h } from '../core/core.js';
import { tp } from '../i18n/i18n-pure.js';
import { ptState } from './for-you-shared.js';
import {
  THRESHOLDS, automaticModeNotice, correctionCheck, correctionOffers, correctionStage, departureText,
  figuresRows, normalizeThreshold, offerLabelKey, offerTarget, offerTipKey, thresholdLabel,
} from './auto-answers-pure.js';

/**
 * `settings` is the last answer of `GET /api/v3/ui/auto-answers` (null until read); `open` keeps
 * the panel open across the redraws of "For You", which rebuild their nodes.
 * @type {{ open: boolean, settings: any, loading: boolean, failed: boolean }}
 */
const aa = { open: false, settings: null, loading: false, failed: false };

/** @returns {void} */
function refreshForYou() {
  /** @type {any} */ (ptState.callbacks).refreshForYou('geste');
}

/**
 * Shows a refusal or an error in the zone of "For You" (a 401 is handled by the shell).
 * @param {any} e
 */
function showError(e) {
  if (e && e.status === 401) return;
  const zone = $('#view-pourtoi .pt-erreur');
  if (zone) clear(zone).appendChild(errorBox(e));
}

/** Repaints every threshold button on the screen from the server's last answer. */
function paintAll() {
  for (const bar of $$('.aa')) paint(bar);
}

/** Reads the threshold and its figures; a failure is shown once and retried on the next open. */
async function loadSettings() {
  if (aa.loading) return;
  aa.loading = true;
  try {
    aa.settings = await api('GET', '/api/v3/ui/auto-answers');
    aa.failed = false;
  } catch (e) {
    aa.failed = true;
    showError(e);
  } finally {
    aa.loading = false;
    paintAll();
  }
}

/**
 * Sets the global threshold. The panel changes only when the server confirms the new value.
 * @param {string} threshold
 */
async function setThreshold(threshold) {
  try {
    aa.settings = await api('PUT', '/api/v3/ui/auto-answers', { threshold });
    paintAll();
    refreshForYou();
  } catch (e) {
    showError(e);
  }
}

/**
 * The panel: the four thresholds (the chosen one pressed), what they answered, and the notice of
 * automatic mode.
 * @param {HTMLElement} pop
 * @param {string} threshold
 */
function fillPanel(pop, threshold) {
  clear(pop);
  pop.appendChild(h('div', { class: 'aa-pop-h' }, h('b', { text: tp('aa.panel_title') })));
  pop.appendChild(h('p', { class: 'aa-expl', text: tp('aa.panel_explain') }));
  pop.appendChild(h('div', { class: 'aa-thrs' }, THRESHOLDS.map((v) => h('button', {
    class: 'aa-thr', type: 'button', 'aria-pressed': String(v === threshold),
    text: thresholdLabel(v), onclick: () => setThreshold(v),
  }))));
  const rows = figuresRows(aa.settings && aa.settings.figures);
  if (rows.length) {
    pop.appendChild(h('p', { class: 'aa-expl', text: tp('aa.fig_intro') }));
    for (const r of rows) {
      pop.appendChild(h('div', { class: 'aa-fig', text: tp('aa.fig_line', {
        threshold: thresholdLabel(r.threshold), option1: r.option1, other: r.other, text: r.textOnly,
      }) }));
    }
  } else {
    pop.appendChild(h('p', { class: 'aa-fig', text: tp('aa.fig_empty') }));
  }
  const notice = automaticModeNotice(threshold);
  if (notice) pop.appendChild(h('p', { class: 'aa-note', text: notice }));
}

/**
 * Paints one threshold button and its panel from `aa`.
 * @param {HTMLElement} bar
 */
function paint(bar) {
  const s = aa.settings;
  const threshold = normalizeThreshold(s && s.setting ? s.setting.threshold : null);
  const label = $('.aa-lbl', bar);
  if (label) label.textContent = s ? tp('aa.pill', { threshold: thresholdLabel(threshold) }) : tp('aa.pill_loading');
  const pop = $('.aa-pop', bar);
  if (!pop) return;
  pop.hidden = !aa.open;
  if (s) fillPanel(pop, threshold);
}

/**
 * The threshold button at the top of "For you", with its panel. Built on each redraw; the open
 * state and the server's answer are kept in `aa`.
 * @returns {HTMLElement}
 */
export function autoAnswersBar() {
  const btn = h('button', { class: 'aa-btn', type: 'button', title: tp('aa.pill_tip'),
    'aria-expanded': String(aa.open) },
  h('span', { class: 'aa-dot', 'aria-hidden': 'true' }),
  h('span', { class: 'aa-lbl' }));
  const pop = h('div', { class: 'aa-pop', hidden: !aa.open });
  const bar = h('div', { class: 'aa' }, btn, pop);
  btn.onclick = () => {
    aa.open = !aa.open;
    btn.setAttribute('aria-expanded', String(aa.open));
    paintAll();
    // Opening the panel reads the server again: the figures are the server's, never a guess.
    if (aa.open) {
      aa.failed = false;
      void loadSettings();
    }
  };
  paint(bar);
  if (aa.settings === null && !aa.failed) void loadSettings();
  return bar;
}

/**
 * The time a card's automatic answer leaves, as a time of day; null when it stays with the person.
 * @param {any} q a question of `GET /api/v3/ui/for-you`
 * @returns {HTMLElement | null}
 */
export function departureLine(q) {
  const text = departureText(q.auto_departs_at, (d) => fmtHM.format(d));
  return text ? h('div', { class: 'aa-dep', text }) : null;
}

/**
 * "I'll answer": takes the card so no automatic answer leaves. The card leaves its automatic
 * departure only when the server confirms the hold and the next read shows it.
 * @param {any} q a question of `GET /api/v3/ui/for-you`
 * @returns {HTMLElement}
 */
export function holdButton(q) {
  const b = h('button', { class: 'aa-hold', type: 'button', title: tp('aa.hold_tip'), text: tp('aa.hold') });
  b.onclick = async () => {
    b.disabled = true;
    try {
      await api('POST', `/api/v3/ui/question/${encodeURIComponent(String(q.request_id))}/hold`, {});
      refreshForYou();
    } catch (e) {
      b.disabled = false;
      showError(e);
    }
  };
  return b;
}

/**
 * The correction of an automatic answer, by card. Its state lives here, not in the nodes: "For
 * You" rebuilds its nodes on each read, and the box must keep what the human typed, the facts and
 * the offers across them. `views` holds the redraw of the box on screen, per card.
 * @type {Record<string, { open: boolean, reading: boolean, facts: any, draft: string, sending: boolean, offering: boolean, done: boolean, err: any }>}
 */
const boxes = {};
/** @type {Record<string, () => void>} */
const views = {};

/** @param {string} rid */
function boxState(rid) {
  if (!boxes[rid]) boxes[rid] = { open: false, reading: false, facts: null, draft: '', sending: false, offering: false, done: false, err: null };
  return boxes[rid];
}

/** @param {string} rid */
function redrawBox(rid) {
  const redraw = views[rid];
  if (redraw) redraw();
}

/**
 * Reads the facts before a correction: what the session did since its answer, and whether anybody
 * will read the correction.
 * @param {string} rid
 */
async function openBox(rid) {
  const s = boxState(rid);
  s.open = true;
  s.err = null;
  if (aa.settings === null) void loadSettings();
  if (!s.facts) {
    s.reading = true;
    redrawBox(rid);
    try {
      s.facts = await api('GET', `/api/v3/ui/question/${encodeURIComponent(rid)}/correction`);
    } catch (e) {
      s.err = e;
    } finally {
      s.reading = false;
    }
  }
  redrawBox(rid);
}

/**
 * Sends the correction once, when the rule allows it (a sent answer, a text or an option). The
 * box shows "corrected" only once the server answers.
 * @param {string} rid
 */
async function sendCorrection(rid) {
  const s = boxState(rid);
  if (!s.facts) return;
  const check = correctionCheck({ body: s.draft, options: [] }, s.facts);
  if (check.ok === false) {
    s.err = check.reason;
    redrawBox(rid);
    return;
  }
  s.sending = true;
  s.err = null;
  redrawBox(rid);
  try {
    await api('POST', `/api/v3/ui/question/${encodeURIComponent(rid)}/correction`, { body: s.draft.trim(), options: [] });
    s.done = true;
    s.draft = '';
  } catch (e) {
    s.err = e;
  } finally {
    s.sending = false;
  }
  redrawBox(rid);
}

/**
 * The offer chosen after a correction: it changes one threshold, and only on the human's click. The
 * box shows the new value once the server confirms it, then reads the card's facts again.
 * @param {string} rid
 * @param {'raise' | 'stop'} kind
 */
async function offer(rid, kind) {
  const s = boxState(rid);
  const target = s.facts ? offerTarget(kind, s.facts) : null;
  if (!target) return;
  s.offering = true;
  s.err = null;
  redrawBox(rid);
  try {
    if (target.scope === 'project') {
      await api('PUT', `/api/v3/ui/projects/${encodeURIComponent(String(target.projectId))}/auto-answers`,
        { threshold: target.threshold });
    } else {
      aa.settings = await api('PUT', '/api/v3/ui/auto-answers', { threshold: target.threshold });
      paintAll();
    }
    s.facts = { ...s.facts, threshold: target.threshold, threshold_scope: target.scope };
  } catch (e) {
    s.err = e;
  } finally {
    s.offering = false;
    redrawBox(rid);
  }
}

/**
 * The "automatic" mark of a sent answer, and its correction: a form that opens on the facts, one
 * correction at most, then the offers. Clicks stop at the box: the card below opens its thread.
 * @param {any} ex the excerpt of the card (`automatic` and `request_id` set)
 * @returns {HTMLElement}
 */
export function correctionBox(ex) {
  const rid = String(ex.request_id);
  const box = h('div', { class: 'aa-box', onclick: (/** @type {Event} */ ev) => ev.stopPropagation(),
    onkeydown: (/** @type {Event} */ ev) => ev.stopPropagation() });
  const render = () => {
    const s = boxState(rid);
    const stage = correctionStage(s);
    clear(box);
    box.appendChild(h('span', { class: 'aa-mark', text: tp('aa.mark') }));
    if (stage === 'closed') {
      box.appendChild(h('button', { class: 'aa-correct', type: 'button', text: tp('aa.correct'),
        onclick: () => void openBox(rid) }));
      return;
    }
    if (stage === 'reading') box.appendChild(h('p', { class: 'aa-fact', text: tp('aa.loading') }));
    if (stage === 'failed') {
      box.appendChild(h('button', { class: 'aa-correct', type: 'button', text: tp('aa.retry'),
        onclick: () => void openBox(rid) }));
    }
    if (stage === 'not_sent') box.appendChild(h('p', { class: 'aa-note', text: tp('aa.correct_not_sent') }));
    if ((stage === 'form' || stage === 'done') && s.facts) {
      const f = s.facts;
      if (f.nobody_will_read) box.appendChild(h('p', { class: 'aa-note', text: tp('aa.nobody') }));
      box.appendChild(h('p', { class: 'aa-fact', text: tp('aa.facts_msgs', { n: f.agent_messages }) }));
      box.appendChild(h('p', { class: 'aa-fact', text: tp('aa.facts_decisions', { n: (f.decisions || []).length }) }));
      box.appendChild(h('p', { class: 'aa-fact', text: tp('aa.facts_launches', { n: f.launched_sessions }) }));
    }
    if (stage === 'form') {
      const ta = h('textarea', { class: 'aa-input', rows: '3', placeholder: tp('aa.correct_placeholder'),
        'aria-label': tp('aa.correct_placeholder'), disabled: s.sending });
      ta.value = s.draft;
      ta.addEventListener('input', () => { s.draft = ta.value; });
      box.appendChild(ta);
      box.appendChild(h('p', { class: 'aa-fact', text: tp('aa.correct_hint') }));
      box.appendChild(h('button', { class: 'aa-correct', type: 'button', disabled: s.sending,
        text: tp('aa.correct_send'), onclick: () => void sendCorrection(rid) }));
    }
    if (stage === 'done') {
      box.appendChild(h('p', { class: 'aa-fact', text: tp('aa.corrected') }));
      const offers = s.facts ? correctionOffers(s.facts) : [];
      box.appendChild(h('div', { class: 'aa-offers' }, offers.map((k) => h('button', {
        class: 'aa-offer', type: 'button', disabled: s.offering,
        title: tp(offerTipKey(k, s.facts)), text: tp(offerLabelKey(k, s.facts)),
        onclick: () => void offer(rid, k),
      }))));
    }
    if (s.err) {
      if (typeof s.err === 'string') box.appendChild(h('p', { class: 'aa-note', text: tp(`aa.err_${s.err}`) }));
      else box.appendChild(errorBox(s.err));
    }
  };
  views[rid] = render;
  render();
  return box;
}
