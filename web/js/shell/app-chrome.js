/*
 * Odea v2 — app-chrome.js:
 * Header secondary `...` menu (appearance, language, attachments display, logins, lock),
 * mobile "Plus" overflow menu + badge relay, and Machines / Teams / Logins tab & container
 * bootstrap.
 *
 * Native ES module, no build tool; leaf module initialized by app.js.
 */

import { $, $$, clear, h } from '../core/core.js';
import { displayGroup } from '../attachments/attachments.js';
import { applyLanguageDom, languageGroup } from '../i18n/i18n.js';
import { tp } from '../i18n/i18n-pure.js';
import { bindMenu } from '../core/menu.js';
import { SCREENS, moreViewIds } from './screens-pure.js';
import { themeGroup } from './theme.js';

/** @typedef {import('./screens-pure.js').ScreenDefinition} ScreenDefinition */

const MORE_VIEWS = moreViewIds();

/** @type {Record<string, Array<[string, Record<string, string>]>>} */
const MENU_ICONS = {
  personnes: [['circle', { cx: '9', cy: '9', r: '3.2' }],
    ['path', { d: 'M3 19c.9-3 3.2-4.5 6-4.5s5.1 1.5 6 4.5M16 6.5a3 3 0 0 1 0 5.6M18 14.8c1.4.6 2.4 2 3 4.2' }]],
  enroll: [['path', { d: 'M12 3 4 7v5c0 4.5 3.4 8 8 9 4.6-1 8-4.5 8-9V7z' }],
    ['path', { d: 'm9 12 2 2 4-4' }]],
  connexions: [['path', { d: 'M4 6h16M4 12h16M4 18h10' }]],
  verrou: [['rect', { x: '5', y: '11', width: '14', height: '9', rx: '2' }],
    ['path', { d: 'M8 11V8a4 4 0 0 1 8 0v3' }]],
};

/** @type {Record<string, string[]>} */
const MENU_HELPS = {
  personnes: ['menu.personnes', 'menu.personnes_aide'],
  connexions: ['menu.connexions', 'menu.connexions_aide'],
  verrou: ['menu.lock', 'menu.lock_aide'],
};

/**
 * @param {string} key
 * @returns {SVGSVGElement}
 */
function svgMenu(key) {
  const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
  svg.setAttribute('viewBox', '0 0 24 24');
  svg.setAttribute('aria-hidden', 'true');
  for (const [tag, attrs] of MENU_ICONS[key] || MENU_ICONS.connexions) {
    const el = document.createElementNS('http://www.w3.org/2000/svg', tag);
    for (const [k, v] of Object.entries(attrs)) el.setAttribute(k, v);
    svg.appendChild(el);
  }
  return svg;
}

/**
 * Sets icon and help line if the entry is still a bare label.
 * @param {HTMLElement | null} btn
 * @param {string} key
 * @param {string | null} [titleKey]
 * @param {string | null} [helpKey]
 */
function dressEntry(btn, key, titleKey = null, helpKey = null) {
  if (!btn) return;
  if (key === 'verrou') btn.classList.add('menu-lock');
  if ($('.menu-help', btn)) return;
  const badge = $('[data-badge]', btn);
  const pair = (titleKey && helpKey) ? [titleKey, helpKey] : MENU_HELPS[key];
  if (!pair) return;
  const [name, help] = pair.map((k) => tp(k));
  clear(btn);
  btn.append(
    h('span', { class: 'menu-ic', 'aria-hidden': 'true' }, svgMenu(key)),
    h('span', { class: 'menu-txt' },
      h('span', { class: 'menu-name', text: name }),
      h('span', { class: 'menu-help', text: help })),
  );
  if (badge) { badge.classList.add('menu-bd'); btn.append(badge); }
}

/**
 * @param {string} key
 * @param {Record<string, unknown>} attrs
 * @param {string | null} [titleKey]
 * @param {string | null} [helpKey]
 */
function createEntry(key, attrs, titleKey = null, helpKey = null) {
  const btn = h('button', { class: 'menu-item', type: 'button', role: 'menuitem', ...attrs });
  dressEntry(btn, key, titleKey, helpKey);
  return btn;
}

/**
 * @param {ScreenDefinition} screen
 */
function createNavTab(screen) {
  const badge = screen.badge === 'enrollments'
    ? h('span', { class: 'badge', 'data-badge': '', hidden: true })
    : screen.badge === 'documents'
      ? h('span', { class: 'badge docs-badge', 'data-docs-badge': '', hidden: true })
      : screen.badge === 'for_you'
        ? h('span', { class: 'badge', 'data-qt-badge': '', hidden: true })
        : null;
  if (screen.shortTitleKey && screen.titleKey) {
    return h('button', { class: 'tab', type: 'button', dataset: { view: screen.id }, hidden: !!screen.adminOnly },
      h('span', { class: 'long', text: tp(screen.titleKey) }),
      h('span', { class: 'short', text: tp(screen.shortTitleKey) }),
      badge);
  }
  const label = screen.titleKey ? tp(screen.titleKey) : screen.id;
  return h('button', { class: 'tab', type: 'button', dataset: { view: screen.id }, hidden: !!screen.adminOnly }, label, badge);
}

/**
 * Adds the tabs, the "Plus" entries, the menu entries and the view containers the
 * screen definitions ask for, when they are missing.
 * @param {HTMLElement | null} nav
 * @param {HTMLElement | null} main
 * @param {HTMLElement | null} morePop
 * @param {HTMLElement | null} menuPop
 */
function ensureScreenChrome(nav, main, morePop, menuPop) {
  const lockBtn = $('#lock-btn');
  for (const screen of SCREENS) {
    if (screen.nav && nav && !$(`.tab[data-view="${screen.id}"]`, nav)) {
      const btn = createNavTab(screen);
      const after = screen.insertAfter ? $(`.tab[data-view="${screen.insertAfter}"]`, nav) : null;
      if (after && after.nextSibling) nav.insertBefore(btn, after.nextSibling);
      else nav.insertBefore(btn, $('.tab[data-view="admin"]', nav) || $('#plus-btn', nav));
    }
    if (screen.more && morePop && !$(`.more-item[data-view="${screen.id}"]`, morePop)) {
      const label = screen.titleKey ? tp(screen.titleKey) : screen.id;
      morePop.append(h('button', { class: 'menu-item more-item', type: 'button', dataset: { view: screen.id }, role: 'menuitem' },
        label, h('span', { class: 'badge', 'data-plus-ligne': '', hidden: true })));
    }
    if (screen.menu && !screen.adminOnly && screen.titleKey && screen.helpKey && menuPop && lockBtn && !$(`.menu-item[data-view="${screen.id}"]`, menuPop)) {
      menuPop.insertBefore(createEntry(screen.id, { dataset: { view: screen.id } }, screen.titleKey, screen.helpKey), lockBtn);
    }
    if (main && !$(`#view-${screen.id}`, main)) {
      const aria = screen.ariaKey ? tp(screen.ariaKey) : (screen.titleKey ? tp(screen.titleKey) : screen.id);
      main.append(h('section', { class: 'view', id: `view-${screen.id}`, 'aria-label': aria }));
    }
  }
}

/**
 * Bootstraps header secondary menu, mobile "Plus" overflow bar, and tab/view containers.
 */
/**
 * @param {{lock: HTMLElement, onGuestArrival: (code: string, connected: null) => void}} deps
 */
export function initChrome({ lock, onGuestArrival }) {
  const menuBtn = $('#menu-btn');
  const menuBtnBottom = $('#menu-btn-bottom');
  const menuPop = $('#menu-pop');
  const nav = $('.nav');
  const main = $('main');
  const moreBtn = $('#plus-btn');
  const popMore = $('#plus-pop');
  ensureScreenChrome(nav, main, popMore, menuPop);

  const menuEntries = () => $$('button', menuPop).filter((b) => !b.hidden && !b.hasAttribute('data-theme-choix'));
  const menuItemsForNav = () => {
    const theme = $('[data-theme-choix].on', menuPop) || $('[data-theme-choix]', menuPop);
    return theme ? [theme, ...menuEntries()] : menuEntries();
  };

  const mainMenuCtrl = (menuBtn && menuPop) ? bindMenu({
    triggers: [menuBtn, menuBtnBottom],
    panel: menuPop,
    closeOnTab: false,
    outsideIgnore: '.menu-wrap, #menu-btn-bottom',
    focusSelector: '[data-theme-choix].on, button:not([hidden])',
    getItems: menuItemsForNav,
    onOpen: ({ trigger }) => {
      menuPop.classList.toggle('from-bottom', Boolean(trigger && trigger === menuBtnBottom));
    },
    onClose: () => {
      menuPop.classList.remove('from-bottom');
    },
  }) : null;

  function closeMenu() {
    if (mainMenuCtrl) mainMenuCtrl.close(false);
  }

  /** @param {string} view */
  function markMore(view) {
    if (moreBtn) moreBtn.classList.toggle('on', MORE_VIEWS.includes(view));
  }

  function relayPillsMore() {
    if (!moreBtn || !popMore) return;
    let total = 0;
    for (const v of MORE_VIEWS) {
      const b = $('.nav .tab[data-view="' + v + '"] .badge:not([hidden])');
      const txt = b ? b.textContent.trim() : '';
      const n = txt ? (parseInt(txt, 10) || 1) : 0;
      const line = $('.more-item[data-view="' + v + '"] [data-plus-ligne]', popMore);
      if (line) { line.textContent = txt; line.hidden = !n; }
      total += n;
    }
    const pt = $('[data-plus-badge]', moreBtn);
    if (pt) { pt.textContent = total ? String(total) : ''; pt.hidden = !total; }
  }

  const moreMenuCtrl = (moreBtn && popMore) ? bindMenu({
    trigger: moreBtn,
    panel: popMore,
    outsideIgnore: '#plus-pop, #plus-btn',
    onOpen: () => { relayPillsMore(); },
  }) : null;

  function closeMore() {
    if (moreMenuCtrl) moreMenuCtrl.close(false);
  }

  if (moreBtn && popMore) {
    const tabs = MORE_VIEWS.map((v) => $('.nav .tab[data-view="' + v + '"]')).filter(Boolean);
    const obs = typeof MutationObserver === 'function' ? new MutationObserver(relayPillsMore) : null;
    if (obs) for (const o of tabs) obs.observe(o, { subtree: true, childList: true, characterData: true, attributes: true, attributeFilter: ['hidden'] });
  }

  // Guest arrival link on the lock screen
  const box = $('.lock-box', lock);
  if (box && !$('.lock-invitation', box)) {
    box.appendChild(h('button', { class: 'link lock-invitation', type: 'button', text: tp('lock.have_invitation'),
      onclick: () => onGuestArrival('', null) }));
  }

  // Appearance and Language groups at the top of the "..." menu
  const lockBtn = $('#lock-btn');
  if (menuPop && !$('.menu-theme', menuPop)) menuPop.insertBefore(themeGroup(), menuPop.firstChild);
  const theme = menuPop && $('.menu-theme', menuPop);
  if (theme && !$('.menu-lang', menuPop)) theme.after(languageGroup());

  // Separators, Escape footer, and dressing of bare entries
  if (menuPop) {
    dressEntry($('.menu-item[data-view="personnes"]', menuPop), 'personnes');
    dressEntry($('.menu-item[data-view="connexions"]', menuPop), 'connexions');
    dressEntry($('#lock-btn'), 'verrou');
    if (theme && !(theme.nextElementSibling && theme.nextElementSibling.classList.contains('menu-sep'))) {
      theme.after(h('div', { class: 'menu-sep', role: 'separator' }));
    }
    if (lockBtn && !(lockBtn.previousElementSibling && lockBtn.previousElementSibling.classList.contains('menu-sep'))) {
      lockBtn.before(h('div', { class: 'menu-sep', role: 'separator' }));
    }
    if (!$('.menu-footer', menuPop)) {
      menuPop.appendChild(h('div', { class: 'menu-footer' }, h('kbd', { text: tp('menu.esc') }), tp('menu.close')));
    }
  }

  // "Attachments in the thread" under Language / Appearance
  const anchor = $('#menu-pop .menu-lang') || $('#menu-pop .menu-theme');
  if (anchor && !$('#menu-pop .menu-affichage')) anchor.after(displayGroup());
  applyLanguageDom();

  return { closeMenu, closeMore, markMore };
}
