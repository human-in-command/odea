// @ts-check
/*
 * Odea — menu.js:
 * Shared menu controller and builders used across all screens.
 * Handles Escape, outside click, resize/scroll dismissal (for portals), focus return,
 * aria-expanded / aria-haspopup, and arrow/Home/End keyboard navigation once.
 */

import { clear, h } from './core-dom.js';
import { computeMenuPosition, menuKeyDecision, MENU_ITEM_SELECTOR, normalizeMenuItems } from './menu-pure.js';

/** @typedef {import('./menu-pure.js').MenuItemSpec} MenuItemSpec */

/**
 * @typedef {{
 *   id: number,
 *   panel: HTMLElement,
 *   triggers: HTMLElement[],
 *   activeTrigger: HTMLElement | null,
 *   orientation: 'vertical' | 'horizontal' | 'both',
 *   itemSelector: string,
 *   getItems: ((panel: HTMLElement) => HTMLElement[]) | null,
 *   focusSelector: string | null,
 *   closeOnTab: boolean,
 *   closeOnItemClick: boolean,
 *   closeOnOutsideClick: boolean,
 *   closeOnScroll: boolean,
 *   closeOnResize: boolean,
 *   outsideIgnore: string | ((target: Element) => boolean) | null,
 *   portal: boolean,
 *   removeOnClose: boolean,
 *   manageHidden: boolean,
 *   onClose: ((ctx: { restoreFocus: boolean, trigger: HTMLElement | null, panel: HTMLElement }) => void) | null,
 *   close: (restoreFocus?: boolean) => void,
 * }} ActiveMenu
 */

let nextMenuId = 1;
/** @type {ActiveMenu | null} */
let activeMenu = null;
/** @type {Document | null} */
let boundDoc = null;
/** @type {(Window & typeof globalThis) | null} */
let boundWin = null;

/** Whether any shared menu is currently open. */
export function hasOpenMenu() {
  return activeMenu !== null;
}

/**
 * Closes the currently open menu, if any.
 * @param {boolean} [restoreFocus]
 */
export function closeActiveMenu(restoreFocus = false) {
  if (activeMenu) activeMenu.close(restoreFocus);
}

/**
 * @param {Element | null} el
 * @returns {boolean}
 */
function isVisibleElement(el) {
  if (!el) return false;
  const htmlEl = /** @type {HTMLElement} */ (el);
  if (htmlEl.hidden) return false;
  if (typeof el.closest === 'function' && el.closest('[hidden]')) return false;
  if (htmlEl.offsetParent !== undefined) return htmlEl.offsetParent !== null || (typeof getComputedStyle === 'function' && getComputedStyle(el).position === 'fixed');
  return true;
}

/**
 * @param {ActiveMenu} menu
 * @returns {HTMLElement[]}
 */
function queryMenuItems(menu) {
  if (menu.getItems) return menu.getItems(menu.panel).filter((el) => isVisibleElement(el));
  if (typeof menu.panel.querySelectorAll !== 'function') return [];
  const all = /** @type {HTMLElement[]} */ ([...menu.panel.querySelectorAll(menu.itemSelector)]);
  return all.filter((el) => isVisibleElement(el));
}

/**
 * @param {Element | null} target
 * @param {ActiveMenu} menu
 * @returns {boolean}
 */
function isInsideMenuOrIgnore(target, menu) {
  if (!target) return false;
  if (typeof menu.panel.contains === 'function' && menu.panel.contains(target)) return true;
  for (const t of menu.triggers) {
    if (t === target || (typeof t.contains === 'function' && t.contains(target))) return true;
  }
  if (typeof menu.outsideIgnore === 'function') return menu.outsideIgnore(target);
  if (typeof menu.outsideIgnore === 'string' && typeof target.closest === 'function') {
    return Boolean(target.closest(menu.outsideIgnore));
  }
  return false;
}

/** @param {MouseEvent} ev */
function onDocClick(ev) {
  if (!activeMenu || !activeMenu.closeOnOutsideClick) return;
  const target = /** @type {Element | null} */ (ev.target);
  if (!isInsideMenuOrIgnore(target, activeMenu)) activeMenu.close(false);
}

/** @param {KeyboardEvent} ev */
function onDocKeyDown(ev) {
  const menu = activeMenu;
  if (!menu) return;
  const doc = typeof document !== 'undefined' ? document : null;
  const activeEl = doc ? /** @type {HTMLElement | null} */ (doc.activeElement) : null;
  const tag = activeEl ? String(activeEl.tagName || '').toUpperCase() : '';
  const inTextInput = tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT';
  const items = queryMenuItems(menu);
  const activeIndex = activeEl ? items.indexOf(activeEl) : -1;
  const onTrigger = Boolean(activeEl && menu.triggers.includes(activeEl));
  const insidePanel = Boolean(activeEl && typeof menu.panel.contains === 'function' && menu.panel.contains(activeEl));

  const decision = menuKeyDecision(ev, {
    orientation: menu.orientation,
    activeIndex,
    count: items.length,
    inTextInput,
    closeOnTab: menu.closeOnTab,
    insideOrTrigger: insidePanel || onTrigger || activeIndex >= 0 || ev.key === 'Escape',
  });

  if (decision.action === 'ignore') return;
  if (decision.preventDefault) ev.preventDefault();
  if (decision.stopPropagation) ev.stopPropagation();

  if (decision.action === 'close') {
    menu.close(decision.restoreFocus);
    return;
  }
  if (decision.action === 'focus') {
    const target = items[decision.nextIndex];
    if (target && typeof target.focus === 'function') target.focus({ preventScroll: true });
  }
}

/** @param {Event} ev */
function onDocScroll(ev) {
  const menu = activeMenu;
  if (!menu || !menu.closeOnScroll) return;
  const target = /** @type {Node | null} */ (ev.target);
  if (target && typeof menu.panel.contains === 'function' && menu.panel.contains(target)) return;
  menu.close(false);
}

function onWinResize() {
  if (activeMenu && activeMenu.closeOnResize) activeMenu.close(false);
}

function attachGlobalMenuListeners() {
  const doc = typeof document !== 'undefined' ? document : null;
  const win = typeof window !== 'undefined' ? window : null;
  if (doc && boundDoc !== doc) {
    detachGlobalMenuListeners();
    boundDoc = doc;
    doc.addEventListener('click', onDocClick);
    doc.addEventListener('keydown', onDocKeyDown, true);
    doc.addEventListener('scroll', onDocScroll, true);
  }
  if (win && boundWin !== win) {
    boundWin = win;
    win.addEventListener('resize', onWinResize);
  }
}

function detachGlobalMenuListeners() {
  if (boundDoc) {
    boundDoc.removeEventListener('click', onDocClick);
    boundDoc.removeEventListener('keydown', onDocKeyDown, true);
    boundDoc.removeEventListener('scroll', onDocScroll, true);
    boundDoc = null;
  }
  if (boundWin) {
    boundWin.removeEventListener('resize', onWinResize);
    boundWin = null;
  }
}

/**
 * Focuses the initial target inside an open menu.
 * @param {ActiveMenu} menu
 */
function focusInitialMenuItem(menu) {
  if (menu.focusSelector && typeof menu.panel.querySelector === 'function') {
    const preferred = /** @type {HTMLElement | null} */ (menu.panel.querySelector(menu.focusSelector));
    if (preferred && isVisibleElement(preferred) && typeof preferred.focus === 'function') {
      preferred.focus({ preventScroll: true });
      return;
    }
  }
  const items = queryMenuItems(menu);
  if (items.length && typeof items[0].focus === 'function') {
    items[0].focus({ preventScroll: true });
  }
}

/**
 * Sets ARIA attributes on a menu trigger and panel.
 * @param {HTMLElement[]} triggers
 * @param {HTMLElement} panel
 * @param {string | null} role
 * @param {string | null} label
 */
function applyMenuAria(triggers, panel, role, label) {
  if (role && !panel.getAttribute('role')) panel.setAttribute('role', role);
  if (label) panel.setAttribute('aria-label', label);
  for (const t of triggers) {
    if (!t.getAttribute('aria-haspopup')) t.setAttribute('aria-haspopup', 'menu');
    if (t.getAttribute('aria-expanded') === null) t.setAttribute('aria-expanded', 'false');
  }
}

/**
 * Attaches click and keyboard handlers to menu trigger elements.
 * @param {Array<{ el: HTMLElement, onClick: (ev: Event) => void, onKeyDown: (ev: KeyboardEvent) => void }>} bindings
 * @param {HTMLElement[]} triggers
 * @param {{ bindClick: boolean, bindKeyDown: boolean, isOpen: () => boolean, getActiveTrigger: () => HTMLElement | null, open: (opts: { trigger: HTMLElement, focus?: boolean }) => void, close: (restoreFocus?: boolean) => void }} ctx
 */
function rebindMenuTriggers(bindings, triggers, ctx) {
  for (const b of bindings) {
    b.el.removeEventListener('click', b.onClick);
    b.el.removeEventListener('keydown', b.onKeyDown);
  }
  bindings.length = 0;
  for (const t of triggers) {
    const onClick = (/** @type {Event} */ ev) => {
      ev.stopPropagation();
      if (ctx.isOpen() && ctx.getActiveTrigger() === t) ctx.close(false);
      else ctx.open({ trigger: t });
    };
    const onKeyDown = (/** @type {KeyboardEvent} */ ev) => {
      const isNativeBtn = String(t.tagName || '').toUpperCase() === 'BUTTON';
      if (ev.key === 'ArrowDown' && !ctx.isOpen()) {
        ev.preventDefault(); ev.stopPropagation(); ctx.open({ trigger: t, focus: true });
        return;
      }
      if (!isNativeBtn && (ev.key === 'Enter' || ev.key === ' ')) {
        ev.preventDefault(); ev.stopPropagation();
        if (ctx.isOpen() && ctx.getActiveTrigger() === t) ctx.close(true);
        else ctx.open({ trigger: t, focus: true });
      }
    };
    if (ctx.bindClick) t.addEventListener('click', onClick);
    if (ctx.bindKeyDown) t.addEventListener('keydown', onKeyDown);
    bindings.push({ el: t, onClick, onKeyDown });
  }
}

/**
 * Builds an active menu registry entry.
 * @param {number} id
 * @param {HTMLElement} panel
 * @param {HTMLElement[]} triggers
 * @param {HTMLElement | null} activeTrigger
 * @param {Parameters<typeof bindMenu>[0]} opts
 * @param {(restoreFocus?: boolean) => void} close
 * @returns {ActiveMenu}
 */
function buildActiveMenuEntry(id, panel, triggers, activeTrigger, opts, close) {
  return {
    id,
    panel,
    triggers,
    activeTrigger,
    orientation: opts.orientation || 'vertical',
    itemSelector: opts.itemSelector || MENU_ITEM_SELECTOR,
    getItems: opts.getItems || null,
    focusSelector: opts.focusSelector || null,
    closeOnTab: opts.closeOnTab !== false,
    closeOnItemClick: opts.closeOnItemClick !== false,
    closeOnOutsideClick: opts.closeOnOutsideClick !== false,
    closeOnScroll: Boolean(opts.closeOnScroll),
    closeOnResize: Boolean(opts.closeOnResize),
    outsideIgnore: opts.outsideIgnore || null,
    portal: Boolean(opts.portal),
    removeOnClose: Boolean(opts.removeOnClose),
    manageHidden: opts.manageHidden !== false,
    onClose: opts.onClose || null,
    close,
  };
}

/**
 * Binds a reusable menu controller to one or more triggers and a menu panel.
 * @param {{
 *   trigger?: HTMLElement | null,
 *   triggers?: (HTMLElement | null)[],
 *   panel: HTMLElement,
 *   role?: string | null,
 *   label?: string | null,
 *   orientation?: 'vertical' | 'horizontal' | 'both',
 *   itemSelector?: string,
 *   getItems?: ((panel: HTMLElement) => HTMLElement[]) | null,
 *   focusSelector?: string | null,
 *   focusOnOpen?: boolean,
 *   closeOnTab?: boolean,
 *   closeOnItemClick?: boolean,
 *   closeOnOutsideClick?: boolean,
 *   closeOnScroll?: boolean,
 *   closeOnResize?: boolean,
 *   outsideIgnore?: string | ((target: Element) => boolean) | null,
 *   portal?: boolean,
 *   removeOnClose?: boolean,
 *   manageHidden?: boolean,
 *   bindTriggerClick?: boolean,
 *   bindTriggerKeyDown?: boolean,
 *   canOpen?: ((trigger: HTMLElement) => boolean) | null,
 *   onOpen?: ((ctx: { trigger: HTMLElement | null, panel: HTMLElement }) => void) | null,
 *   onClose?: ((ctx: { restoreFocus: boolean, trigger: HTMLElement | null, panel: HTMLElement }) => void) | null,
 * }} opts
 */
export function bindMenu(opts) {
  const id = nextMenuId++;
  /** @type {HTMLElement[]} */
  let triggers = [opts.trigger, ...(opts.triggers || [])].filter(/** @type {(x: HTMLElement | null | undefined) => x is HTMLElement} */ ((x) => Boolean(x)));
  let panel = opts.panel;
  /** @type {HTMLElement | null} */
  let activeTrigger = triggers[0] || null;
  let opened = false;
  const role = opts.role === undefined ? 'menu' : opts.role;
  const manageHidden = opts.manageHidden !== false;

  applyMenuAria(triggers, panel, role, opts.label || null);

  /** @param {boolean} expanded */
  function setExpanded(expanded) {
    for (const t of triggers) {
      if (t) t.setAttribute('aria-expanded', String(expanded));
    }
  }

  /** @param {Event} ev */
  function onPanelClick(ev) {
    if (!opened || opts.closeOnItemClick === false) return;
    const target = /** @type {Element | null} */ (ev.target);
    const btn = target && typeof target.closest === 'function' ? target.closest('button, [role="menuitem"], [role="menuitemradio"], [role="menuitemcheckbox"]') : null;
    if (btn && !/** @type {HTMLButtonElement} */ (btn).disabled) close(false);
  }

  if (opts.closeOnItemClick !== false) panel.addEventListener('click', onPanelClick);

  /** @param {boolean} [restoreFocus] */
  function close(restoreFocus = false) {
    if (!opened) return;
    opened = false;
    const triggerToRestore = activeTrigger;
    if (manageHidden) panel.hidden = true;
    setExpanded(false);
    if (activeMenu && activeMenu.id === id) {
      activeMenu = null;
      detachGlobalMenuListeners();
    }
    if (opts.removeOnClose) panel.remove();
    if (opts.onClose) opts.onClose({ restoreFocus, trigger: triggerToRestore, panel });
    if (restoreFocus && triggerToRestore && triggerToRestore.isConnected && typeof triggerToRestore.focus === 'function') {
      triggerToRestore.focus({ preventScroll: true });
    }
  }

  /** @param {{ trigger?: HTMLElement | null, focus?: boolean }} [openOpts] */
  function open(openOpts = {}) {
    const trig = openOpts.trigger !== undefined ? openOpts.trigger : (triggers[0] || null);
    if (trig && opts.canOpen && !opts.canOpen(trig)) return;
    if (activeMenu && activeMenu.id !== id) activeMenu.close(false);
    activeTrigger = trig;
    opened = true;
    if (manageHidden) panel.hidden = false;
    setExpanded(true);
    const entry = buildActiveMenuEntry(id, panel, triggers, activeTrigger, opts, close);
    activeMenu = entry;
    attachGlobalMenuListeners();
    if (opts.onOpen) opts.onOpen({ trigger: activeTrigger, panel });
    if (openOpts.focus !== false && opts.focusOnOpen !== false) focusInitialMenuItem(entry);
  }

  /** @type {Array<{ el: HTMLElement, onClick: (ev: Event) => void, onKeyDown: (ev: KeyboardEvent) => void }>} */
  const triggerBindings = [];
  const triggerCtx = {
    bindClick: opts.bindTriggerClick !== false,
    bindKeyDown: opts.bindTriggerKeyDown !== false,
    isOpen: () => opened,
    getActiveTrigger: () => activeTrigger,
    open,
    close,
  };
  rebindMenuTriggers(triggerBindings, triggers, triggerCtx);

  return {
    open,
    close,
    isOpen: () => opened,
    /** @param {HTMLElement} nextPanel */
    setPanel(nextPanel) {
      if (nextPanel === panel) return;
      if (opts.closeOnItemClick !== false) panel.removeEventListener('click', onPanelClick);
      panel = nextPanel;
      applyMenuAria(triggers, panel, role, opts.label || null);
      if (opts.closeOnItemClick !== false) panel.addEventListener('click', onPanelClick);
      if (activeMenu && activeMenu.id === id) activeMenu.panel = panel;
    },
    /** @param {HTMLElement | null} nextTrigger */
    setTrigger(nextTrigger) {
      triggers = nextTrigger ? [nextTrigger] : [];
      activeTrigger = triggers[0] || null;
      applyMenuAria(triggers, panel, role, opts.label || null);
      rebindMenuTriggers(triggerBindings, triggers, triggerCtx);
      if (activeMenu && activeMenu.id === id) {
        activeMenu.triggers = triggers;
        activeMenu.activeTrigger = activeTrigger;
      }
    },
    focusFirst() {
      if (activeMenu && activeMenu.id === id) focusInitialMenuItem(activeMenu);
    },
    destroy() {
      close(false);
      if (opts.closeOnItemClick !== false) panel.removeEventListener('click', onPanelClick);
      rebindMenuTriggers(triggerBindings, [], triggerCtx);
    },
  };
}

/**
 * Renders declarative items into an existing menu panel.
 * @param {HTMLElement} panel
 * @param {readonly (MenuItemSpec | '-' | null | undefined | false)[]} items
 * @param {{
 *   itemClass?: string,
 *   dangerClass?: string,
 *   separatorClass?: string,
 *   labelClass?: string,
 *   helpClass?: string,
 *   onBeforeSelect?: (() => void) | null,
 * }} [opts]
 * @returns {HTMLElement[]}
 */
export function fillMenuItems(panel, items, opts = {}) {
  const itemClass = opts.itemClass || 'menu-item';
  const dangerClass = opts.dangerClass || 'danger';
  const sepClass = opts.separatorClass || 'menu-sep';
  /** @type {HTMLElement[]} */
  const buttons = [];

  for (const it of normalizeMenuItems(items)) {
    if (it.separator) {
      panel.appendChild(h('div', { class: sepClass, role: 'separator' }));
      continue;
    }
    const cls = [itemClass, it.className || '', it.danger ? dangerClass : ''].filter(Boolean).join(' ');
    const children = opts.labelClass
      ? [h('span', { class: opts.labelClass, text: it.label || '' }),
        it.help ? h('span', { class: opts.helpClass || 'gs-help', text: it.help }) : null]
      : [it.label || ''];
    const btn = h('button', {
      class: cls,
      type: 'button',
      role: it.role || 'menuitem',
      title: it.title || null,
      'aria-label': it.ariaLabel || null,
      'aria-checked': it.role === 'menuitemradio' || it.role === 'menuitemcheckbox'
        ? (it.checked ? 'true' : 'false') : null,
      disabled: Boolean(it.disabled),
      'aria-disabled': it.disabled ? 'true' : null,
      dataset: it.dataset || null,
    }, ...children);
    if (!it.disabled && it.onSelect) {
      const handler = it.onSelect;
      btn.addEventListener('click', (/** @type {Event} */ ev) => {
        ev.stopPropagation();
        if (opts.onBeforeSelect) opts.onBeforeSelect();
        closeActiveMenu(false);
        handler();
      });
    }
    buttons.push(btn);
    panel.appendChild(btn);
  }
  return buttons;
}

/**
 * Places a floating portal menu panel relative to an anchor element.
 * @param {HTMLElement} panel
 * @param {HTMLElement} anchor
 * @param {{ maxWidth?: number, margin?: number, gap?: number, align?: 'left' | 'right', fallbackHeight?: number }} [opts]
 */
export function positionFloatingMenu(panel, anchor, opts = {}) {
  const rect = anchor.getBoundingClientRect();
  const winW = typeof window !== 'undefined' ? window.innerWidth : 1024;
  const winH = typeof window !== 'undefined' ? window.innerHeight : 768;
  const pos = computeMenuPosition(
    rect,
    { width: panel.offsetWidth, height: panel.offsetHeight },
    { width: winW, height: winH },
    opts,
  );
  panel.style.setProperty('width', `${pos.width}px`);
  panel.style.setProperty('left', `${pos.left}px`);
  panel.style.setProperty('top', `${pos.top}px`);
  panel.dataset.placement = pos.placement;
}

/**
 * Opens a floating portal menu on `document.body` anchored to `anchor`.
 * Supports synchronous or async `fill()` returning `{ titre?, items, erreur? }`.
 * @param {{
 *   anchor: HTMLElement,
 *   fill: () => (Promise<{ titre?: string, items: readonly (MenuItemSpec | '-')[], erreur?: string }> | { titre?: string, items: readonly (MenuItemSpec | '-')[], erreur?: string }),
 *   loadingText?: string,
 *   unavailableTitle?: string,
 *   unavailableText?: string,
 *   panelClass?: string,
 *   titleClass?: string,
 *   itemClass?: string,
 *   separatorClass?: string,
 *   labelClass?: string,
 *   helpClass?: string,
 *   maxWidth?: number,
 *   align?: 'left' | 'right',
 *   onBeforeAction?: (() => void) | null,
 *   onClose?: (() => void) | null,
 * }} opts
 */
export async function openFloatingMenu(opts) {
  closeActiveMenu(false);
  const el = h('div', { class: opts.panelClass || 'gs-menu', role: 'menu' },
    opts.loadingText ? h('div', { class: opts.titleClass || 'gs-menu-title', text: opts.loadingText }) : null);
  document.body.appendChild(el);
  const posOpts = { maxWidth: opts.maxWidth ?? 300, align: opts.align || 'right' };
  positionFloatingMenu(el, opts.anchor, posOpts);

  const ctrl = bindMenu({
    trigger: opts.anchor,
    panel: el,
    portal: true,
    closeOnScroll: true,
    closeOnResize: true,
    removeOnClose: true,
    bindTriggerClick: false,
    bindTriggerKeyDown: false,
    focusOnOpen: false,
    onClose: () => { if (opts.onClose) opts.onClose(); },
  });
  ctrl.open({ trigger: opts.anchor, focus: false });

  /** @type {{ titre?: string, items: readonly (MenuItemSpec | '-')[], erreur?: string }} */
  let content;
  try {
    content = await opts.fill();
  } catch (e) {
    const errObj = /** @type {{ body?: { why?: string } } | null} */ (e);
    content = {
      titre: opts.unavailableTitle || '',
      items: [],
      erreur: (errObj && errObj.body && errObj.body.why) || opts.unavailableText || '',
    };
  }
  if (!ctrl.isOpen() || !el.isConnected) return ctrl;

  clear(el);
  if (content.titre) {
    el.appendChild(h('div', { class: opts.titleClass || 'gs-menu-title', text: content.titre }));
  }
  fillMenuItems(el, content.items || [], {
    itemClass: opts.itemClass || 'gs-item',
    separatorClass: opts.separatorClass || 'gs-sep',
    labelClass: opts.labelClass || 'gs-label',
    helpClass: opts.helpClass || 'gs-help',
    onBeforeSelect: opts.onBeforeAction || null,
  });
  if (content.erreur) {
    el.appendChild(h('div', { class: `${opts.helpClass || 'gs-help'} err`, text: content.erreur }));
  }
  positionFloatingMenu(el, opts.anchor, posOpts);
  ctrl.focusFirst();
  return ctrl;
}
