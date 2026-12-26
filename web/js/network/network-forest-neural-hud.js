// @ts-check

import { tp } from '../i18n/i18n-pure.js';
import { fmtHM } from '../core/core.js';
import { THREAD_MODES, parseThreadsMode } from './network-forest-neural-pure.js';

/** @typedef {import('./network-forest-neural-pure.js').ThreadsDisplayMode} ThreadsDisplayMode */

/** @param {HTMLElement} parent @param {string} cls @param {string} txt */
function appendRow(parent, cls, txt) {
  const p = document.createElement('div');
  p.className = cls;
  p.textContent = txt;
  parent.append(p);
}

/** @param {HTMLElement} tip @param {{ id: number, subject: string, isOpen: boolean, hasHuman: boolean }[]} items @param {number} total */
function appendThreadRows(tip, items, total) {
  if (!items || items.length === 0) return;
  const list = document.createElement('div');
  list.className = 'forest-tip-threads';
  for (const th of items) {
    const row = document.createElement('div');
    row.className = 'forest-tip-thread';
    const dot = document.createElement('span');
    dot.className = `forest-tip-dot ${th.hasHuman ? 'is-human' : 'is-agent'}`;
    dot.setAttribute('aria-hidden', 'true');
    const name = document.createElement('span');
    name.className = 'forest-tip-thread-name';
    name.textContent = th.subject;
    row.append(dot, name);
    if (th.hasHuman) {
      const hum = document.createElement('span');
      hum.className = 'forest-tip-badge is-human';
      hum.textContent = tp('net.forest_tip_human_badge');
      row.append(hum);
    } else if (th.isOpen) {
      const op = document.createElement('span');
      op.className = 'forest-tip-badge is-open';
      op.textContent = tp('net.forest_tip_thread_open');
      row.append(op);
    }
    list.append(row);
  }
  if (total > items.length) {
    appendRow(list, 'forest-tip-row is-muted', tp('net.forest_tip_more_threads', { n: total - items.length }));
  }
  tip.append(list);
}

/** @param {HTMLElement} tip @param {any} summary */
function renderTipContent(tip, summary) {
  tip.textContent = '';
  const head = document.createElement('div');
  head.className = 'forest-tip-head';
  const title = document.createElement('strong');
  title.className = 'forest-tip-title';

  if (summary.kind === 'session') {
    title.textContent = summary.title;
    head.append(title);
    if (summary.repo) {
      const repo = document.createElement('span');
      repo.className = 'forest-tip-badge';
      repo.textContent = summary.repo;
      head.append(repo);
    }
    tip.append(head);
    if (summary.parentName) {
      const at = summary.spawnMs ? ` ${tp('net.forest_tip_at', { time: fmtHM.format(new Date(summary.spawnMs)) })}` : '';
      appendRow(tip, 'forest-tip-row', `${tp('net.forest_tip_spawned_by', { name: summary.parentName })}${at}`);
    } else {
      appendRow(tip, 'forest-tip-row is-muted', tp('net.forest_tip_root'));
    }
    if (summary.childNames.length > 0) {
      const shown = summary.childNames.slice(0, 3).join(', ');
      const extra = summary.childNames.length > 3 ? ` (+${summary.childNames.length - 3})` : '';
      appendRow(tip, 'forest-tip-row', tp('net.forest_tip_spawned', { names: `${shown}${extra}` }));
    }
    if (summary.handoffCount > 0) {
      appendRow(tip, 'forest-tip-row is-relay', tp('net.forest_tip_handoffs', { n: summary.handoffCount }));
    }
    appendThreadRows(tip, summary.threads, summary.totalThreads);
    return;
  }

  if (summary.kind === 'thread') {
    title.textContent = summary.title;
    const state = document.createElement('span');
    state.className = `forest-tip-badge ${summary.isOpen ? 'is-open' : 'is-closed'}`;
    state.textContent = tp(summary.isOpen ? 'net.forest_tip_thread_open' : 'net.forest_tip_thread_closed');
    head.append(title, state);
    if (summary.hasHuman) {
      const hum = document.createElement('span');
      hum.className = 'forest-tip-badge is-human';
      hum.textContent = tp('net.forest_tip_human_badge');
      head.append(hum);
    }
    tip.append(head);
    if (summary.members.length > 0) {
      const shown = summary.members.slice(0, 4).join(', ');
      const extra = summary.members.length > 4 ? ` (+${summary.members.length - 4})` : '';
      appendRow(tip, 'forest-tip-row', tp('net.forest_tip_members', { names: `${shown}${extra}` }));
    }
    appendRow(tip, 'forest-tip-row is-muted', tp('net.forest_tip_msgs', { n: summary.messages }));
    return;
  }

  if (summary.kind === 'relay') {
    title.textContent = tp('net.forest_tip_relay', { name: summary.title });
    head.append(title);
    tip.append(head);
    if (summary.atMs) appendRow(tip, 'forest-tip-row is-muted', tp('net.forest_tip_at', { time: fmtHM.format(new Date(summary.atMs)) }));
  }
}

/** @param {string} swatchClass @param {string} text */
function makeLegendItem(swatchClass, text) {
  const li = document.createElement('li');
  const sw = document.createElement('span');
  sw.className = `forest-lg-swatch ${swatchClass}`;
  sw.setAttribute('aria-hidden', 'true');
  const span = document.createElement('span');
  span.textContent = text;
  li.append(sw, span);
  return li;
}

function buildLegendPanel() {
  const legend = document.createElement('aside');
  legend.className = 'forest-neural-legend';
  legend.hidden = true;
  const legendList = document.createElement('ul');
  legendList.className = 'forest-neural-legend-list';
  legendList.append(
    makeLegendItem('sw-activity', tp('net.forest_lg_activity')),
    makeLegendItem('sw-seam', tp('net.forest_lg_handoff')),
    makeLegendItem('sw-arc', tp('net.forest_lg_exchanges')),
    makeLegendItem('sw-human', tp('net.forest_lg_human')),
  );
  legend.append(legendList);
  return legend;
}

/** @param {{ root: HTMLElement, skyBtn: HTMLButtonElement, threadsMode: ThreadsDisplayMode, onThreadsMode: (m: ThreadsDisplayMode) => void }} input */
export function makeNeuralHud(input) {
  const bar = document.createElement('div');
  bar.className = 'forest-neural-bar';

  const group = document.createElement('div');
  group.className = 'forest-threads-switch';
  group.setAttribute('role', 'group');
  group.setAttribute('aria-label', tp('net.forest_threads_aria'));

  const prefix = document.createElement('span');
  prefix.className = 'forest-threads-prefix';
  prefix.textContent = tp('net.forest_threads_label');
  group.append(prefix);

  const modeLabelKey = (/** @type {ThreadsDisplayMode} */ m) => (
    m === 'exchanges' ? 'net.forest_threads_exchanges' : m === 'open' ? 'net.forest_threads_open' : 'net.forest_threads_hover'
  );
  /** @type {Map<ThreadsDisplayMode, HTMLButtonElement>} */
  const buttons = new Map();
  for (const mode of THREAD_MODES) {
    const btn = document.createElement('button');
    btn.type = 'button';
    btn.className = 'forest-threads-opt';
    btn.dataset.threadsMode = mode;
    btn.textContent = tp(modeLabelKey(mode));
    btn.setAttribute('aria-pressed', mode === input.threadsMode ? 'true' : 'false');
    btn.classList.toggle('on', mode === input.threadsMode);
    btn.addEventListener('click', () => input.onThreadsMode(mode));
    group.append(btn);
    buttons.set(mode, btn);
  }

  const legendBtn = document.createElement('button');
  legendBtn.type = 'button';
  legendBtn.className = 'forest-neural-legend-btn';
  legendBtn.textContent = tp('net.forest_legend_btn');
  legendBtn.setAttribute('aria-expanded', 'false');
  bar.append(group, legendBtn, input.skyBtn);

  const legend = buildLegendPanel();

  const tip = document.createElement('div');
  tip.className = 'forest-neural-tip';
  tip.setAttribute('role', 'status');
  tip.hidden = true;

  /** @param {ThreadsDisplayMode} mode */
  const syncThreadsMode = (mode) => {
    const cur = parseThreadsMode(mode);
    for (const [id, btn] of buttons) {
      const on = id === cur;
      btn.classList.toggle('on', on);
      btn.setAttribute('aria-pressed', on ? 'true' : 'false');
    }
  };
  syncThreadsMode(input.threadsMode);

  /** @param {boolean} open */
  const setLegendOpen = (open) => {
    legend.hidden = !open;
    legendBtn.classList.toggle('on', open);
    legendBtn.setAttribute('aria-expanded', open ? 'true' : 'false');
  };
  legendBtn.addEventListener('click', () => setLegendOpen(legend.hidden));

  /** @param {any} summary @param {number} x @param {number} y */
  const showTip = (summary, x, y) => {
    if (!summary) { tip.hidden = true; return; }
    renderTipContent(tip, summary);
    tip.hidden = false;
    const w = input.root.clientWidth || 1200;
    const h = input.root.clientHeight || 800;
    const tw = Math.min(340, tip.offsetWidth || 280);
    const th = tip.offsetHeight || 110;
    const left = Math.max(12, Math.min(w - tw - 12, x + 16));
    const top = Math.max(54, Math.min(h - th - 16, y - 12));
    tip.style.transform = `translate(${Math.round(left)}px, ${Math.round(top)}px)`;
  };

  input.root.append(bar, legend, tip);
  return {
    bar,
    legend,
    tip,
    syncThreadsMode,
    setLegendOpen,
    showTip,
    dispose() { bar.remove(); legend.remove(); tip.remove(); },
  };
}
