/*
 * Odea v2 — the user's interface, decks-screen-top.js:
 * the top of the deck screen: the back button, the title, the menu and its blocks, the help and its shortcuts, the view and diff toggles, the column and size bars.
 *
 * Native ES module, no build tool; entry point and loading rules: decks-screen.js.
 */

import { h } from '../core/core.js';
import { bindDialog } from '../core/dialog.js';
import { bindMenu } from '../core/menu.js';
import { choiceShortcut } from './decks-pure.js';
import { tp } from '../i18n/i18n-pure.js';
import { keepBoardColumns } from './decks-pure.js';
import { ic, localStorage } from './decks-screen-shared.js';

/** @typedef {import('./decks-screen-work.js').DeckState} DeckState */
/** @typedef {import('./decks-choices-pure.js').DeckChoice} DeckChoice */

/**
 * @typedef {{
 *   quit: () => void, state: DeckState, drawMenu: () => void, draw: (force?: boolean) => void,
 *   setView: (view: string, byHand?: boolean) => void, hostName: HTMLElement,
 * }} TopContext
 */

/**
 * the top of the deck screen: the back button, the title, the menu and its blocks, the help and its shortcuts, the view and diff toggles, the column and size bars.
 * @param {TopContext} ctx
 */
export function createDeckTop({
  quit, state, drawMenu, draw, setView, hostName,
}) {
  // -- the top
  const backB = h('button', { class: 'docv-b trv-retour', type: 'button', 'aria-label': tp('te.back_list'),
    title: tp('te.back_list_esc') }, ic('retour'));
  backB.addEventListener('click', () => quit());
  const onTitle = h('small', { class: 'trv-overtitle' });
  const title = h('h2', { class: 'trv-title' });
  const segG = h('div', { class: 'trv-seg-g', role: 'group', 'aria-label': tp('te.show_blocks_aria') });
  const seg = h('div', { class: 'trv-seg' }, h('span', { class: 'trv-seg-l', 'aria-hidden': 'true', text: tp('te.show') }), segG);
  const bMenu = h('button', { class: 'docv-b trv-menu-b', type: 'button', 'aria-label': tp('de.more_options'), 'aria-expanded': 'false',
    title: tp('de.more_options') }, ic('points'));
  const menu = h('div', { class: 'trv-menu', role: 'menu', hidden: true });
  const menuCtrl = bindMenu({
    trigger: bMenu,
    panel: menu,
    label: tp('de.more_options'),
    outsideIgnore: '.trv-menu-corner',
    itemSelector: 'button:not([hidden])',
    onOpen: () => { state.menu = true; drawMenu(); },
    onClose: () => { state.menu = false; },
  });
  const helpB = h('button', { class: 'docv-b trv-help-b', type: 'button', 'aria-label': tp('te.shortcuts_aria'),
    'aria-expanded': 'false', title: tp('te.shortcuts'), text: '?' });
  const help = h('div', { class: 'trv-help', hidden: true, role: 'dialog', 'aria-label': tp('te.shortcuts') });
  // decision shortcuts follow the document choices
  const SHORTCUTS = {
    trancher: (/** @type {DeckChoice[]} */ ch, /** @type {boolean} */ g) => [...ch.map((c, i) => [choiceShortcut(c, i, ch), c.label.toLowerCase()]),
      ...(g ? [['← → ↑ ↓', tp('te.sc_move')], ['⏎', tp('te.sc_open_list')]] : [[tp('te.key_space'), tp('te.sc_later')], ['J K', tp('te.sc_next_prev')]]),
      ['C', tp('te.sc_remark')], ['G', g ? tp('te.sc_list') : tp('te.sc_grid')]],
    lire: () => [['J K', tp('te.sc_next_prev')], ['C', tp('te.sc_remark')]],
  };
  const helpCtrl = bindDialog({
    trigger: helpB,
    panel: help,
    label: tp('te.shortcuts'),
    outsideIgnore: '.trv-help, .trv-help-b',
    initialFocus: null,
    onOpen: () => { state.helpOpen = true; },
    onClose: () => { state.helpOpen = false; },
  });
  function closeHelp() { helpCtrl.close({ restoreFocus: false }); }
  function destroyTop() { menuCtrl.destroy(); helpCtrl.destroy(); }
  const corner = h('div', { class: 'trv-menu-corner' }, helpB, bMenu, menu, help);
  // the action expected of the human returns to the top bar, next to the menu: "✓ File" and
  // "Next ›" for a document for them, "I've decided — tell the author" and "File without
  // answering" for a deck to decide (the first large when everything is decided, discreet
  // while some remain), "It's for me" for a note. "I'm done" disappears (drawActions).
  const docActions = h('div', { class: 'trv-gdoc', role: 'group', 'aria-label': tp('te.actions_aria') });
  // unified toggle Board mode / Grid + Diff button
  const viewB = (
    /** @type {string} */ view, /** @type {string} */ icon, /** @type {string} */ label,
    /** @type {string | null} */ keyKey = null,
  ) => {
    const b = h('button', { class: 'trv-toggle-b', type: 'button', dataset: { vue: view }, title: keyKey ? `${label} (${keyKey})` : label, 'aria-label': label },
      icon ? ic(icon) : null, h('span', { class: 'trv-toggle-l', text: label }), keyKey ? h('kbd', { text: keyKey }) : null);
    b.addEventListener('click', () => setView(view, true));
    return b;
  };
  const doToggle = (/** @type {string} */ cssClass) => h('div', { class: `trv-toggle ${cssClass}`, role: 'group', 'aria-label': tp('te.mode_aria'), hidden: true },
    // the icon is a TRACES key ('liste', 'grille'), never a translated label: the French
    // words coincide, the English ones do not exist as icons.
    viewB('planche', 'liste', tp('te.mode_board')),
    viewB(tp('te.sc_grid'), 'grille', tp('te.mode_grid'), 'G'));
  const toggle = doToggle('barre');
  const mToggle = doToggle('mobile');
  const colsBar = h('div', { class: 'trv-toggle trv-cols-bar', role: 'group', 'aria-label': tp('te.cols_aria'), hidden: true },
    ...[1, 2, 3].map((n) => {
      const b = h('button', { class: 'trv-toggle-b trv-col-b', type: 'button', dataset: { cols: String(n) },
        title: n === 1 ? tp('te.cols_1_tip') : tp('te.cols_n_tip', { n }) }, h('span', { text: `${n} col.` }));
      b.addEventListener('click', () => {
        state.boardColumnCount = n;
        keepBoardColumns(localStorage(), n);
        draw(true);
      });
      return b;
    }));
  const sizeBar = h('div', { class: 'trv-toggle trv-size-bar', role: 'group', 'aria-label': 'Taille des images' },
    ...(/** @type {[DeckState['imgSize'], string][]} */ ([['s', 'S'], ['m', 'M'], ['l', 'L']])).map(([key, label]) => {
      const b = h('button', { class: `trv-toggle-b trv-size-b${state.imgSize === key ? ' on' : ''}`, type: 'button', dataset: { size: key },
        'aria-pressed': String(state.imgSize === key), title: `Taille d'image ${label}` }, h('span', { text: label }));
      b.addEventListener('click', () => {
        state.imgSize = key;
        try { localStorage()?.setItem('odea.deck.imgSize', key); } catch (e) {}
        hostName.dataset.imgSize = key;
        for (const x of sizeBar.children) {
          const on = x.dataset.size === key;
          x.classList.toggle('on', on);
          x.setAttribute('aria-pressed', String(on));
        }
        draw(true);
      });
      return b;
    }));
  const bDiff = h('button', { class: 'trv-toggle-b trv-diff-btn', type: 'button', hidden: true,
    title: tp('te.diff_tip') }, h('span', { text: '± Diff' }));
  bDiff.addEventListener('click', () => {
    state.hideDiff = !state.hideDiff;
    bDiff.classList.toggle('on', !state.hideDiff);
    draw(true);
  });

  return { backB, onTitle, title, segG, seg, bMenu, menu, menuCtrl, help, helpCtrl, SHORTCUTS, closeHelp, destroyTop, corner, docActions, toggle, mToggle, colsBar, sizeBar, bDiff };
}
