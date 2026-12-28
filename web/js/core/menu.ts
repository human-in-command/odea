import { clear, h } from './core-dom.ts';
import { computeMenuPosition, menuKeyDecision, MENU_ITEM_SELECTOR, normalizeMenuItems } from './menu-pure.ts';
import type { MenuItemSpec } from './menu-pure.ts';

interface ActiveMenu {
  id: number;
  panel: HTMLElement;
  triggers: HTMLElement[];
  activeTrigger: HTMLElement | null;
  orientation: 'vertical' | 'horizontal' | 'both';
  itemSelector: string;
  getItems: ((panel: HTMLElement) => HTMLElement[]) | null;
  focusSelector: string | null;
  closeOnTab: boolean;
  closeOnItemClick: boolean;
  closeOnOutsideClick: boolean;
  closeOnScroll: boolean;
  closeOnResize: boolean;
  outsideIgnore: string | ((target: Element) => boolean) | null;
  portal: boolean;
  removeOnClose: boolean;
  manageHidden: boolean;
  onClose: ((ctx: { restoreFocus: boolean; trigger: HTMLElement | null; panel: HTMLElement }) => void) | null;
  close: (restoreFocus?: boolean) => void;
}

let nextMenuId = 1;
let activeMenu: ActiveMenu | null = null;
let boundDoc: Document | null = null;
let boundWin: (Window & typeof globalThis) | null = null;

export function hasOpenMenu() {
  return activeMenu !== null;
}

export function closeActiveMenu(restoreFocus = false) {
  if (activeMenu) activeMenu.close(restoreFocus);
}

function isVisibleElement(el: Element | null): boolean {
  if (!el) return false;
  const htmlEl = (el as HTMLElement);
  if (htmlEl.hidden) return false;
  if (typeof el.closest === 'function' && el.closest('[hidden]')) return false;
  if (htmlEl.offsetParent !== undefined) return htmlEl.offsetParent !== null || (typeof getComputedStyle === 'function' && getComputedStyle(el).position === 'fixed');
  return true;
}

function queryMenuItems(menu: ActiveMenu): HTMLElement[] {
  if (menu.getItems) return menu.getItems(menu.panel).filter((el) => isVisibleElement(el));
  if (typeof menu.panel.querySelectorAll !== 'function') return [];
  const all = ([...menu.panel.querySelectorAll(menu.itemSelector)] as HTMLElement[]);
  return all.filter((el) => isVisibleElement(el));
}

function isInsideMenuOrIgnore(target: Element | null, menu: ActiveMenu): boolean {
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

function onDocClick(ev: MouseEvent) {
  if (!activeMenu || !activeMenu.closeOnOutsideClick) return;
  const target = (ev.target as Element | null);
  if (!isInsideMenuOrIgnore(target, activeMenu)) activeMenu.close(false);
}

function onDocKeyDown(ev: KeyboardEvent) {
  const menu = activeMenu;
  if (!menu) return;
  const doc = typeof document !== 'undefined' ? document : null;
  const activeEl = doc ? (doc.activeElement as HTMLElement | null) : null;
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

function onDocScroll(ev: Event) {
  const menu = activeMenu;
  if (!menu || !menu.closeOnScroll) return;
  const target = (ev.target as Node | null);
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

function focusInitialMenuItem(menu: ActiveMenu) {
  if (menu.focusSelector && typeof menu.panel.querySelector === 'function') {
    const preferred = (menu.panel.querySelector(menu.focusSelector) as HTMLElement | null);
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

function applyMenuAria(triggers: HTMLElement[], panel: HTMLElement, role: string | null, label: string | null) {
  if (role && !panel.getAttribute('role')) panel.setAttribute('role', role);
  if (label) panel.setAttribute('aria-label', label);
  for (const t of triggers) {
    if (!t.getAttribute('aria-haspopup')) t.setAttribute('aria-haspopup', 'menu');
    if (t.getAttribute('aria-expanded') === null) t.setAttribute('aria-expanded', 'false');
  }
}

function rebindMenuTriggers(
  bindings: Array<{ el: HTMLElement; onClick: (ev: Event) => void; onKeyDown: (ev: KeyboardEvent) => void }>,
  triggers: HTMLElement[],
  ctx: { bindClick: boolean; bindKeyDown: boolean; isOpen: () => boolean; getActiveTrigger: () => HTMLElement | null; open: (opts: { trigger: HTMLElement; focus?: boolean }) => void; close: (restoreFocus?: boolean) => void },
) {
  for (const b of bindings) {
    b.el.removeEventListener('click', b.onClick);
    b.el.removeEventListener('keydown', b.onKeyDown);
  }
  bindings.length = 0;
  for (const t of triggers) {
    const onClick = (ev: Event) => {
      ev.stopPropagation();
      if (ctx.isOpen() && ctx.getActiveTrigger() === t) ctx.close(false);
      else ctx.open({ trigger: t });
    };
    const onKeyDown = (ev: KeyboardEvent) => {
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

function buildActiveMenuEntry(
  id: number,
  panel: HTMLElement,
  triggers: HTMLElement[],
  activeTrigger: HTMLElement | null,
  opts: Parameters<typeof bindMenu>[0],
  close: (restoreFocus?: boolean) => void,
): ActiveMenu {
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

export interface BindMenuOptions {
  trigger?: HTMLElement | null;
  triggers?: (HTMLElement | null)[];
  panel: HTMLElement;
  role?: string | null;
  label?: string | null;
  orientation?: 'vertical' | 'horizontal' | 'both';
  itemSelector?: string;
  getItems?: ((panel: HTMLElement) => HTMLElement[]) | null;
  focusSelector?: string | null;
  focusOnOpen?: boolean;
  closeOnTab?: boolean;
  closeOnItemClick?: boolean;
  closeOnOutsideClick?: boolean;
  closeOnScroll?: boolean;
  closeOnResize?: boolean;
  outsideIgnore?: string | ((target: Element) => boolean) | null;
  portal?: boolean;
  removeOnClose?: boolean;
  manageHidden?: boolean;
  bindTriggerClick?: boolean;
  bindTriggerKeyDown?: boolean;
  canOpen?: ((trigger: HTMLElement) => boolean) | null;
  onOpen?: ((ctx: { trigger: HTMLElement | null; panel: HTMLElement }) => void) | null;
  onClose?: ((ctx: { restoreFocus: boolean; trigger: HTMLElement | null; panel: HTMLElement }) => void) | null;
}

export function bindMenu(opts: BindMenuOptions) {
  const id = nextMenuId++;
  let triggers: HTMLElement[] = [opts.trigger, ...(opts.triggers || [])].filter(((x): x is HTMLElement => Boolean(x)));
  let panel = opts.panel;
  let activeTrigger: HTMLElement | null = triggers[0] || null;
  let opened = false;
  const role = opts.role === undefined ? 'menu' : opts.role;
  const manageHidden = opts.manageHidden !== false;

  applyMenuAria(triggers, panel, role, opts.label || null);

  function setExpanded(expanded: boolean) {
    for (const t of triggers) {
      if (t) t.setAttribute('aria-expanded', String(expanded));
    }
  }

  function onPanelClick(ev: Event) {
    if (!opened || opts.closeOnItemClick === false) return;
    const target = (ev.target as Element | null);
    const btn = target && typeof target.closest === 'function' ? target.closest('button, [role="menuitem"], [role="menuitemradio"], [role="menuitemcheckbox"]') : null;
    if (btn && !(btn as HTMLButtonElement).disabled) close(false);
  }

  if (opts.closeOnItemClick !== false) panel.addEventListener('click', onPanelClick);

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

  function open(openOpts: { trigger?: HTMLElement | null; focus?: boolean } = {}) {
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

  const triggerBindings: Array<{ el: HTMLElement; onClick: (ev: Event) => void; onKeyDown: (ev: KeyboardEvent) => void }> = [];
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
    setPanel(nextPanel: HTMLElement) {
      if (nextPanel === panel) return;
      if (opts.closeOnItemClick !== false) panel.removeEventListener('click', onPanelClick);
      panel = nextPanel;
      applyMenuAria(triggers, panel, role, opts.label || null);
      if (opts.closeOnItemClick !== false) panel.addEventListener('click', onPanelClick);
      if (activeMenu && activeMenu.id === id) activeMenu.panel = panel;
    },
    setTrigger(nextTrigger: HTMLElement | null) {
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

export function fillMenuItems(
  panel: HTMLElement,
  items: readonly (MenuItemSpec | '-' | null | undefined | false)[],
  opts: {
    itemClass?: string;
    dangerClass?: string;
    separatorClass?: string;
    labelClass?: string;
    helpClass?: string;
    onBeforeSelect?: (() => void) | null;
  } = {},
): HTMLElement[] {
  const itemClass = opts.itemClass || 'menu-item';
  const dangerClass = opts.dangerClass || 'danger';
  const sepClass = opts.separatorClass || 'menu-sep';
  const buttons: HTMLElement[] = [];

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
      btn.addEventListener('click', (ev: Event) => {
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

export function positionFloatingMenu(
  panel: HTMLElement,
  anchor: HTMLElement,
  opts: { maxWidth?: number; margin?: number; gap?: number; align?: 'left' | 'right'; fallbackHeight?: number } = {},
) {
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

export async function openFloatingMenu(opts: {
  anchor: HTMLElement;
  fill: () => Promise<{ title?: string; items: readonly (MenuItemSpec | '-')[]; error?: string }> | { title?: string; items: readonly (MenuItemSpec | '-')[]; error?: string };
  loadingText?: string;
  unavailableTitle?: string;
  unavailableText?: string;
  panelClass?: string;
  titleClass?: string;
  itemClass?: string;
  separatorClass?: string;
  labelClass?: string;
  helpClass?: string;
  maxWidth?: number;
  align?: 'left' | 'right';
  onBeforeAction?: (() => void) | null;
  onClose?: (() => void) | null;
}) {
  closeActiveMenu(false);
  const el = h('div', { class: opts.panelClass || 'gs-menu', role: 'menu' },
    opts.loadingText ? h('div', { class: opts.titleClass || 'gs-menu-title', text: opts.loadingText }) : null);
  document.body.appendChild(el);
  const posOpts = { maxWidth: opts.maxWidth ?? 300, align: opts.align || 'right' as const };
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

  let content: { title?: string; items: readonly (MenuItemSpec | '-')[]; error?: string };
  try {
    content = await opts.fill();
  } catch (e) {
    const errObj = (e as { body?: { why?: string } } | null);
    content = {
      title: opts.unavailableTitle || '',
      items: [],
      error: (errObj && errObj.body && errObj.body.why) || opts.unavailableText || '',
    };
  }
  if (!ctrl.isOpen() || !el.isConnected) return ctrl;

  clear(el);
  if (content.title) {
    el.appendChild(h('div', { class: opts.titleClass || 'gs-menu-title', text: content.title }));
  }
  fillMenuItems(el, content.items || [], {
    itemClass: opts.itemClass || 'gs-item',
    separatorClass: opts.separatorClass || 'gs-sep',
    labelClass: opts.labelClass || 'gs-label',
    helpClass: opts.helpClass || 'gs-help',
    onBeforeSelect: opts.onBeforeAction || null,
  });
  if (content.error) {
    el.appendChild(h('div', { class: `${opts.helpClass || 'gs-help'} err`, text: content.error }));
  }
  positionFloatingMenu(el, opts.anchor, posOpts);
  ctrl.focusFirst();
  return ctrl;
}
