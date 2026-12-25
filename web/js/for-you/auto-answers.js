// The display follows the server only: a click (threshold, "I'll answer", correction)
// waits for the server response before showing anything new.
import { $, $$, api, clear, errorBox, fmtHM, h } from '../core/core.js';
import { tp } from '../i18n/i18n-pure.js';
import { ptState } from './for-you-shared.js';
import {
  THRESHOLDS, automaticModeNotice, correctionCheck, correctionOffers, correctionStage, departureText,
  figuresRows, normalizeThreshold, offerLabelKey, offerTarget, offerTipKey, thresholdLabel,
} from './auto-answers-pure.js';

/**
 * open persists across "For You" redraws, which rebuild DOM nodes.
 * @type {{ open: boolean, settings: any, loading: boolean, failed: boolean }}
 */
const aa = { open: false, settings: null, loading: false, failed: false };

/** @returns {void} */
function refreshForYou() {
  /** @type {any} */ (ptState.callbacks).refreshForYou('geste');
}

/**
 * 401 is handled by the shell.
 * @param {any} e
 */
function showError(e) {
  if (e && e.status === 401) return;
  const zone = $('#view-pourtoi .pt-erreur');
  if (zone) clear(zone).appendChild(errorBox(e));
}

function paintAll() {
  for (const bar of $$('.aa')) paint(bar);
}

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
 * @param {any} q
 * @returns {HTMLElement | null}
 */
export function departureLine(q) {
  const text = departureText(q.auto_departs_at, (d) => fmtHM.format(d));
  return text ? h('div', { class: 'aa-dep', text }) : null;
}

/**
 * @param {any} q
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
 * State lives outside DOM nodes so "For You" redraws preserve drafts, facts, and offers.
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
 * Stop propagation so clicks and keys in the box do not open the card's thread.
 * @param {any} ex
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
