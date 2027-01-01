
import { h } from '../core/core.ts';
import { bindDialog } from '../core/dialog.ts';
import { bindMenu } from '../core/menu.ts';
import { choiceShortcut } from './decks-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { keepBoardColumns } from './decks-pure.ts';
import { ic, localStorage } from './decks-screen-shared.ts';
import { ONE_AT_A_TIME_KEY } from './decks-screen-work.ts';

export type DeckState = import('./decks-screen-work.ts').DeckState;
export type DeckChoice = import('./decks-choices-pure.ts').DeckChoice;

export type TopContext = {
   quit: () => void, state: DeckState, drawMenu: () => void, draw: (force?: boolean) => void,
   hostName: HTMLElement,
 };

export function createDeckTop({
  quit, state, drawMenu, draw, hostName,
}: TopContext) {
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
  const SHORTCUTS = {
    trancher: (ch: DeckChoice[]) => [...ch.map((c, i) => [choiceShortcut(c, i, ch), c.label.toLowerCase()]),
      [tp('te.key_space'), tp('te.sc_later')], ['J K', tp('te.sc_next_prev')], ['C', tp('te.sc_remark')]],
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
  const docActions = h('div', { class: 'trv-gdoc', role: 'group', 'aria-label': tp('te.actions_aria') });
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
  const sizeBar = h('div', { class: 'trv-toggle trv-size-bar', role: 'group', 'aria-label': tp('te.img_size_aria') },
    ...(([['s', 'S'], ['m', 'M'], ['l', 'L']] as [DeckState['imgSize'], string][])).map(([key, label]) => {
      const b = h('button', { class: `trv-toggle-b trv-size-b${state.imgSize === key ? ' on' : ''}`, type: 'button', dataset: { size: key },
        'aria-pressed': String(state.imgSize === key), title: tp('te.img_size_tip', { size: label }) }, h('span', { text: label }));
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

  const bOne = h('button', { class: 'trv-toggle-b trv-one-btn', type: 'button', hidden: true, 'aria-pressed': 'false',
    'aria-label': tp('te.one_at_a_time'), title: tp('te.one_at_a_time_tip') }, ic('agrandir'), h('span', { text: tp('te.one_at_a_time') }));
  bOne.addEventListener('click', () => {
    state.oneAtATime = !state.oneAtATime;
    state.atEnd = false;
    state.sectionHeader = null;
    try { localStorage()?.setItem(ONE_AT_A_TIME_KEY, state.oneAtATime ? '1' : '0'); } catch (e) {}
    draw(true);
  });

  return { bOne, backB, onTitle, title, segG, seg, bMenu, menu, menuCtrl, help, helpCtrl, SHORTCUTS, closeHelp, destroyTop, corner, docActions, colsBar, sizeBar, bDiff };
}
