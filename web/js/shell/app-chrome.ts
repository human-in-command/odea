import { $, $$, clear, h } from '../core/core.ts';
import { displayGroup } from '../attachments/attachments.ts';
import { applyLanguageDom, languageGroup } from '../i18n/i18n.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { bindMenu } from '../core/menu.ts';
import { bindPopoverClamp } from './popover-clamp.ts';
import { SCREENS, moreViewIds } from './screens-pure.ts';
import { themeGroup } from './theme.ts';
import type { ScreenDefinition } from './screens-pure.ts';

const MORE_VIEWS = moreViewIds();

const MENU_ICONS: Record<string, Array<[string, Record<string, string>]>> = {
  people: [['circle', { cx: '9', cy: '9', r: '3.2' }],
    ['path', { d: 'M3 19c.9-3 3.2-4.5 6-4.5s5.1 1.5 6 4.5M16 6.5a3 3 0 0 1 0 5.6M18 14.8c1.4.6 2.4 2 3 4.2' }]],
  enroll: [['path', { d: 'M12 3 4 7v5c0 4.5 3.4 8 8 9 4.6-1 8-4.5 8-9V7z' }],
    ['path', { d: 'm9 12 2 2 4-4' }]],
  account: [['circle', { cx: '12', cy: '8', r: '4' }], ['path', { d: 'M4 21c1.5-4 4.5-6 8-6s6.5 2 8 6' }]],
  lock: [['rect', { x: '5', y: '11', width: '14', height: '9', rx: '2' }],
    ['path', { d: 'M8 11V8a4 4 0 0 1 8 0v3' }]],
};

const MENU_HELPS: Record<string, string[]> = {
  people: ['menu.personnes', 'menu.personnes_aide'],
  account: ['menu.account', 'menu.account_help'],
  lock: ['menu.lock', 'menu.lock_aide'],
};

function svgMenu(key: string): SVGSVGElement {
  const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
  svg.setAttribute('viewBox', '0 0 24 24');
  svg.setAttribute('aria-hidden', 'true');
  for (const [tag, attrs] of MENU_ICONS[key] || MENU_ICONS.account) {
    const el = document.createElementNS('http://www.w3.org/2000/svg', tag);
    for (const [k, v] of Object.entries(attrs)) el.setAttribute(k, v);
    svg.appendChild(el);
  }
  return svg;
}

function dressEntry(btn: HTMLElement | null, key: string, titleKey: string | null = null, helpKey: string | null = null): void {
  if (!btn) return;
  if (key === 'lock') btn.classList.add('menu-lock');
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

function createEntry(key: string, attrs: Record<string, unknown>, titleKey: string | null = null, helpKey: string | null = null) {
  const btn = h('button', { class: 'menu-item', type: 'button', role: 'menuitem', ...attrs });
  dressEntry(btn, key, titleKey, helpKey);
  return btn;
}

function createNavTab(screen: ScreenDefinition) {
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

function ensureScreenChrome(nav: HTMLElement | null, main: HTMLElement | null, morePop: HTMLElement | null, menuPop: HTMLElement | null): void {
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

function ensureAccountKindTag(): void {
  const wordmark = $('.top .wordmark');
  if (!wordmark || $('.top .account-kind')) return;
  const tag = h('span', { class: 'account-kind' });
  const label = () => { tag.textContent = tp('shell.administration_account'); };
  label();
  addEventListener('odea:lang', label);
  wordmark.after(tag);
}

export function initChrome({ lock, onGuestArrival }: { lock: HTMLElement; onGuestArrival: (code: string, connected: null) => void }) {
  const menuBtn = $('#menu-btn');
  const menuBtnBottom = $('#menu-btn-bottom');
  const menuPop = $('#menu-pop');
  const nav = $('.nav');
  const main = $('main');
  const moreBtn = $('#plus-btn');
  const popMore = $('#plus-pop');
  ensureScreenChrome(nav, main, popMore, menuPop);
  ensureAccountKindTag();

  const menuEntries = () => $$('button, select', menuPop).filter((b) => !b.hidden && !b.hasAttribute('data-theme-choice'));
  const menuItemsForNav = () => {
    const theme = $('[data-theme-choice].on', menuPop) || $('[data-theme-choice]', menuPop);
    return theme ? [theme, ...menuEntries()] : menuEntries();
  };

  const menuClamp = menuPop ? bindPopoverClamp(menuPop) : null;
  const mainMenuCtrl = (menuBtn && menuPop) ? bindMenu({
    triggers: [menuBtn, menuBtnBottom],
    panel: menuPop,
    closeOnTab: false,
    outsideIgnore: '.menu-wrap, #menu-btn-bottom',
    focusSelector: '[data-theme-choice].on, button:not([hidden])',
    getItems: menuItemsForNav,
    onOpen: ({ trigger }) => {
      menuPop.classList.toggle('from-bottom', Boolean(trigger && trigger === menuBtnBottom));
      if (menuClamp) menuClamp.clamp();
    },
    onClose: () => {
      menuPop.classList.remove('from-bottom');
      if (menuClamp) menuClamp.reset();
    },
  }) : null;

  function closeMenu(): void {
    if (mainMenuCtrl) mainMenuCtrl.close(false);
  }

  function markMore(view: string): void {
    if (moreBtn) moreBtn.classList.toggle('on', MORE_VIEWS.includes(view));
  }

  function relayPillsMore(): void {
    if (!moreBtn || !popMore) return;
    let total = 0;
    for (const v of MORE_VIEWS) {
      const b = $('.nav .tab[data-view="' + v + '"] .badge:not([hidden])');
      const txt = b ? b.textContent!.trim() : '';
      const n = txt ? (parseInt(txt, 10) || 1) : 0;
      const line = $('.more-item[data-view="' + v + '"] [data-plus-ligne]', popMore);
      if (line) { line.textContent = txt; line.hidden = !n; }
      total += n;
    }
    const pt = $('[data-plus-badge]', moreBtn);
    if (pt) { pt.textContent = total ? String(total) : ''; pt.hidden = !total; }
  }

  const moreClamp = popMore ? bindPopoverClamp(popMore) : null;
  const moreMenuCtrl = (moreBtn && popMore) ? bindMenu({
    trigger: moreBtn,
    panel: popMore,
    outsideIgnore: '#plus-pop, #plus-btn',
    onOpen: () => {
      relayPillsMore();
      if (moreClamp) moreClamp.clamp();
    },
    onClose: () => {
      if (moreClamp) moreClamp.reset();
    },
  }) : null;

  function closeMore(): void {
    if (moreMenuCtrl) moreMenuCtrl.close(false);
  }

  if (moreBtn && popMore) {
    const tabs = MORE_VIEWS.map((v) => $('.nav .tab[data-view="' + v + '"]')).filter(Boolean) as HTMLElement[];
    const obs = typeof MutationObserver === 'function' ? new MutationObserver(relayPillsMore) : null;
    if (obs) for (const o of tabs) obs.observe(o, { subtree: true, childList: true, characterData: true, attributes: true, attributeFilter: ['hidden'] });
  }

  const box = $('.lock-box', lock);
  if (box && !$('.lock-invitation', box)) {
    box.appendChild(h('button', { class: 'link lock-invitation', type: 'button', text: tp('lock.have_invitation'),
      onclick: () => onGuestArrival('', null) }));
  }

  const lockBtn = $('#lock-btn');
  if (menuPop && !$('.menu-theme', menuPop)) menuPop.insertBefore(themeGroup(), menuPop.firstChild);
  const theme = menuPop && $('.menu-theme', menuPop);
  if (theme && !$('.menu-lang', menuPop)) theme.after(languageGroup());

  if (menuPop) {
    dressEntry($('.menu-item[data-view="personnes"]', menuPop), 'people');
    dressEntry($('.menu-item[data-view="account"]', menuPop), 'account');
    dressEntry($('#lock-btn'), 'lock');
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

  const anchor = $('#menu-pop .menu-lang') || $('#menu-pop .menu-theme');
  if (anchor && !$('#menu-pop .menu-affichage')) anchor.after(displayGroup());
  applyLanguageDom();

  return { closeMenu, closeMore, markMore };
}
