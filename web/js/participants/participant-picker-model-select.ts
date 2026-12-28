
import { tp } from '../i18n/i18n-pure.ts';
import { clear, h } from '../core/core.ts';
import {
  chosenModelLabel, currentIndex, initialModel, listText, modelCatalog, pickerKey,
} from '../machines/machines-pure.ts';
import { modelOptions } from './participant-picker-pure.ts';

export type LaunchOffer = import('./participant-picker-pure.ts').LaunchOffer;
export type ModelOption = import('./participant-picker-pure.ts').ModelOption;

export type ModelChoice = { id: number, machine: string, tool: string, level?: string, model?: string,
  modelKey?: string | null };

export type ModelSelector = { el: HTMLElement, maj: () => void };

export type SelectorHost = {
  offerOf: (l: ModelChoice) => LaunchOffer | null;
  onChosen: () => void;
};

export type SelectorDom = ReturnType<typeof buildSelectorDom>;

export type SelectorState = { opened: boolean, index: number, viewLines: ModelOption[],
  cat: { id: string }[] };

function buildSelectorDom(l: ModelChoice, aria: string) {
  const button = ((h('button', {
    type: 'button', class: 'ppl-add-sel cp-model-button',
    'aria-haspopup': 'listbox', 'aria-expanded': 'false',
  })) as HTMLButtonElement);
  const q = ((h('input', {
    type: 'search', class: 'ppl-add-sel cp-modele-q',
    placeholder: tp('cp.search_model_ph'), 'aria-label': tp('cp.search_model'),
    autocomplete: 'off', spellcheck: 'false', role: 'combobox', 'aria-autocomplete': 'list',
    'aria-expanded': 'false',
  })) as HTMLInputElement);
  const list = ((h('div', { class: 'cp-model-list', role: 'listbox', id: `cp-modeles-${l.id}` })) as HTMLElement);
  const remainder = ((h('div', { class: 'cp-model-rest', role: 'status' })) as HTMLElement);
  const panel = ((h('div', { class: 'cp-model-panel', hidden: true }, q, list, remainder)) as HTMLElement);
  const el = ((h('div', { class: 'cp-model', hidden: true }, button, panel)) as HTMLElement);
  button.setAttribute('aria-controls', list.id);
  q.setAttribute('aria-controls', list.id);
  return { button, q, list, remainder, panel, el, aria };
}

function closePanel(dom: SelectorDom, state: SelectorState) {
  state.opened = false;
  dom.panel.hidden = true;
  dom.button.setAttribute('aria-expanded', 'false');
  dom.q.setAttribute('aria-expanded', 'false');
  dom.q.value = '';
}

function paintOptions(dom: SelectorDom, state: SelectorState, l: ModelChoice, options: { lines: ModelOption[], reste: number, total: number }, choose: (i: number) => void) {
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

function paintSelector(host: SelectorHost, dom: SelectorDom, state: SelectorState, l: ModelChoice, choose: (i: number) => void) {
  const o: Partial<LaunchOffer> = host.offerOf(l) || {};
  state.cat = modelCatalog(o.models || []);
  if (!state.cat.length) { dom.el.hidden = true; l.model = ''; closePanel(dom, state); return; }
  dom.el.hidden = false;
  const key = `${l.machine}|${l.tool}`;
  // A chosen level drives the model: never overwrite its model with the
  // catalogue initial, or the form proposes one model and launches another (#1039).
  if (l.modelKey !== key) { l.modelKey = key; l.model = l.level ? l.model : initialModel(o); }
  if (l.model && !state.cat.some((m) => m.id === l.model)) l.model = '';
  const { button } = dom;
  button.textContent = chosenModelLabel(state.cat, l.model);
  button.title = l.model ? `${button.textContent} — ${l.model}` : tp('cp.tool_default_model');
  button.setAttribute('aria-label', `${dom.aria} : ${button.textContent}`);
  if (!state.opened) return;
  paintOptions(dom, state, l, modelOptions(o, state.cat, dom.q.value), choose);
}

function wireSelector(dom: SelectorDom, state: SelectorState, { paint, open, close, choose }: { paint: () => void, open: () => void, close: () => void, choose: (i: number) => void }) {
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
  const outside = (ev: PointerEvent) => {
    if (!el.isConnected) { document.removeEventListener('pointerdown', outside); return; }
    if (state.opened && !el.contains((ev.target as Node))) { close(); paint(); }
  };
  document.addEventListener('pointerdown', outside);
}

export function createModelSelector(host: SelectorHost, l: ModelChoice, aria: string, onChoice?: () => void): ModelSelector {
  const dom = buildSelectorDom(l, aria);
  const state: SelectorState = { opened: false, index: 0, viewLines: [], cat: [] };
  const close = () => closePanel(dom, state);

  const choose = (i: number) => {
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
    const o: Partial<LaunchOffer> = host.offerOf(l) || {};
    state.index = currentIndex(modelOptions(o, state.cat, '').lines, l.model);
    paint();
    dom.q.focus();
  };

  wireSelector(dom, state, { paint, open, close, choose });
  return { el: dom.el, maj: paint };
}
