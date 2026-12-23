/*
 * Odea v2 — participant-picker-model-select.js: the model selector of one launch of the
 * participant picker modal (see participant-picker.js): a button that opens a searchable,
 * keyboard-driven list of the models of the offer, grouped by family.
 *
 * Native ES module, no build tool; wired by participant-picker-models.js.
 */

import { tp } from '../i18n/i18n-pure.js';
import { clear, h } from '../core/core.js';
import {
  chosenModelLabel, currentIndex, initialModel, listText, modelCatalog, pickerKey,
} from '../machines/machines-pure.js';
import { modelOptions } from './participant-picker-pure.js';

/** @typedef {import('./participant-picker-pure.js').LaunchOffer} LaunchOffer */
/** @typedef {import('./participant-picker-pure.js').ModelOption} ModelOption */

/**
 * The part of a draft or of a line the selector reads and writes.
 * @typedef {{ id: number, machine: string, tool: string, level?: string, model?: string,
 *   modelKey?: string | null }} ModelChoice
 */

/**
 * The selector: its element and its repaint.
 * @typedef {{ el: HTMLElement, maj: () => void }} ModelSelector
 */

/**
 * What the selector needs of the window.
 * @typedef {object} SelectorHost
 * @property {(l: ModelChoice) => LaunchOffer | null} offerOf
 * @property {() => void} onChosen
 */

/** @typedef {ReturnType<typeof buildSelectorDom>} SelectorDom */

/** The state of one selector. */
/** @typedef {{ opened: boolean, index: number, viewLines: ModelOption[],
 *   cat: { id: string }[], agora: string | null }} SelectorState */

/** @param {ModelChoice} l @param {string} aria */
function buildSelectorDom(l, aria) {
  const button = /** @type {HTMLButtonElement} */ (h('button', {
    type: 'button', class: 'ppl-add-sel cp-model-button',
    'aria-haspopup': 'listbox', 'aria-expanded': 'false',
  }));
  const q = /** @type {HTMLInputElement} */ (h('input', {
    type: 'search', class: 'ppl-add-sel cp-modele-q',
    placeholder: tp('cp.search_model_ph'), 'aria-label': tp('cp.search_model'),
    autocomplete: 'off', spellcheck: 'false', role: 'combobox', 'aria-autocomplete': 'list',
    'aria-expanded': 'false',
  }));
  const list = /** @type {HTMLElement} */ (h('div', { class: 'cp-model-list', role: 'listbox', id: `cp-modeles-${l.id}` }));
  const remainder = /** @type {HTMLElement} */ (h('div', { class: 'cp-model-rest', role: 'status' }));
  const panel = /** @type {HTMLElement} */ (h('div', { class: 'cp-model-panel', hidden: true }, q, list, remainder));
  const el = /** @type {HTMLElement} */ (h('div', { class: 'cp-model', hidden: true }, button, panel));
  button.setAttribute('aria-controls', list.id);
  q.setAttribute('aria-controls', list.id);
  return { button, q, list, remainder, panel, el, aria };
}

/** @param {SelectorDom} dom @param {SelectorState} state */
function closePanel(dom, state) {
  state.opened = false;
  dom.panel.hidden = true;
  dom.button.setAttribute('aria-expanded', 'false');
  dom.q.setAttribute('aria-expanded', 'false');
  dom.q.value = '';
}

/**
 * @param {SelectorDom} dom @param {SelectorState} state @param {ModelChoice} l
 * @param {{ lines: ModelOption[], reste: number, total: number }} options
 * @param {(i: number) => void} choose
 */
function paintOptions(dom, state, l, options, choose) {
  const { list, remainder, q } = dom;
  state.viewLines = options.lines;
  if (state.index >= state.viewLines.length) state.index = state.viewLines.length ? 0 : -1;
  clear(list);
  state.viewLines.forEach((line, i) => {
    const id = `${list.id}-${i}`;
    list.appendChild(h('button', {
      type: 'button', role: 'option', id, tabindex: '-1',
      class: 'cp-model-opt' + (line.defaut ? ' defaut' : '') + (i === state.index ? ' actif' : ''),
      'aria-selected': line.id === (l.model || '') ? 'true' : 'false',
      title: line.title, onclick: () => choose(i),
    },
    h('span', { class: 'fp-opt-top', text: line.libelle }),
    line.subtitle ? h('span', { class: 'fp-opt-under', text: line.subtitle }) : null));
  });
  remainder.textContent = listText(options);
  remainder.hidden = !remainder.textContent;
  const isActive = list.querySelector('.actif');
  if (isActive) {
    q.setAttribute('aria-activedescendant', isActive.id);
    isActive.scrollIntoView({ block: 'nearest' });
  } else q.removeAttribute('aria-activedescendant');
}

/**
 * Repaints the button, and the list when it is open.
 * @param {SelectorHost} host @param {SelectorDom} dom @param {SelectorState} state
 * @param {ModelChoice} l @param {(i: number) => void} choose
 */
function paintSelector(host, dom, state, l, choose) {
  /** @type {Partial<LaunchOffer>} */
  const o = host.offerOf(l) || {};
  state.cat = modelCatalog(o.models || []);
  state.agora = o.agora_model || null;
  if (!state.cat.length) { dom.el.hidden = true; l.model = ''; closePanel(dom, state); return; }
  dom.el.hidden = false;
  const key = `${l.machine}|${l.tool}`;
  // A chosen level drives the model: never overwrite its model with the
  // catalogue initial, or the form proposes one model and launches another (#1039).
  if (l.modelKey !== key) { l.modelKey = key; l.model = l.level ? l.model : initialModel(o); }
  if (l.model && !state.cat.some((m) => m.id === l.model)) l.model = '';
  const fCur = (o.model_descriptions || {})[l.model || state.agora || ''];
  const repCur = fCur && fCur.benchmark ? ` (${fCur.benchmark})` : '';
  const { button } = dom;
  button.textContent = chosenModelLabel(state.cat, l.model, state.agora) + repCur;
  button.title = l.model ? `${button.textContent} — ${l.model}` : tp('cp.tool_default_model');
  button.setAttribute('aria-label', `${dom.aria} : ${button.textContent}`);
  if (!state.opened) return;
  paintOptions(dom, state, l, modelOptions(o, state.cat, state.agora, dom.q.value), choose);
}

/**
 * Wires the button, the search field, the keyboard and the click outside.
 * @param {SelectorDom} dom @param {SelectorState} state
 * @param {{ paint: () => void, open: () => void, close: () => void, choose: (i: number) => void }} acts
 */
function wireSelector(dom, state, { paint, open, close, choose }) {
  const { button, q, el } = dom;
  button.addEventListener('click', () => (state.opened ? (close(), paint()) : open()));
  button.addEventListener('keydown', (ev) => {
    if (ev.key === 'ArrowDown' && !state.opened) { ev.preventDefault(); open(); }
    if (ev.key === 'Escape' && state.opened) { ev.preventDefault(); ev.stopPropagation(); close(); paint(); }
  });
  q.addEventListener('input', () => { state.index = 0; paint(); });
  q.addEventListener('keydown', (ev) => {
    const keys = ['ArrowDown', 'ArrowUp', 'Home', 'End', 'Enter', 'Escape'];
    if (!keys.includes(ev.key)) return;
    ev.preventDefault();
    ev.stopPropagation();
    const next = pickerKey({ index: state.index, n: state.viewLines.length, requete: q.value }, ev.key);
    state.index = next.index;
    if (next.action === 'effacer') { q.value = ''; state.index = 0; paint(); return; }
    if (next.action === 'fermer') { close(); paint(); button.focus(); return; }
    if (next.action === 'choisir') { choose(state.index); return; }
    paint();
  });
  /** @param {PointerEvent} ev */
  const outside = (ev) => {
    if (!el.isConnected) { document.removeEventListener('pointerdown', outside); return; }
    if (state.opened && !el.contains(/** @type {Node} */ (ev.target))) { close(); paint(); }
  };
  document.addEventListener('pointerdown', outside);
}

/**
 * The model selector of a draft or of a line. `onChoice` follows a choice of the human.
 * @param {SelectorHost} host
 * @param {ModelChoice} l
 * @param {string} aria
 * @param {() => void} [onChoice]
 * @returns {ModelSelector}
 */
export function createModelSelector(host, l, aria, onChoice) {
  const dom = buildSelectorDom(l, aria);
  /** @type {SelectorState} */
  const state = { opened: false, index: 0, viewLines: [], cat: [], agora: null };
  const close = () => closePanel(dom, state);

  /** @param {number} i */
  const choose = (i) => {
    const line = state.viewLines[i];
    if (!line) return;
    l.model = line.id;
    close();
    paint();
    if (onChoice) onChoice();
    host.onChosen();
    dom.button.focus();
  };
  const paint = () => paintSelector(host, dom, state, l, choose);
  const open = () => {
    if (dom.el.hidden) return;
    state.opened = true;
    dom.panel.hidden = false;
    dom.button.setAttribute('aria-expanded', 'true');
    dom.q.setAttribute('aria-expanded', 'true');
    dom.q.value = '';
    /** @type {Partial<LaunchOffer>} */
    const o = host.offerOf(l) || {};
    state.index = currentIndex(modelOptions(o, state.cat, state.agora, '').lines, l.model);
    paint();
    dom.q.focus();
  };

  wireSelector(dom, state, { paint, open, close, choose });
  return { el: dom.el, maj: paint };
}
