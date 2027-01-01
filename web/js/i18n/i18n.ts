import { $, h } from '../core/core.ts';
import {
  KEY,
  LANGUAGE_REGISTRY,
  effectiveLanguage,
  isLanguageLoaded,
  loadLanguage,
  normalizeLanguage,
  readLanguage,
  setAppLanguage,
  setOnFallbackLoaded,
  translate,
  writeLanguage,
} from './i18n-pure.ts';
import { SCREENS } from '../shell/screens-pure.ts';

function storage(): Storage | null {
  try { return window.localStorage; } catch { return null; }
}

let serverLang: string | null = null;
let storedChoice = readLanguage(storage());
let langActive = effectiveLanguage(storedChoice, typeof navigator !== 'undefined' ? navigator.language : null, serverLang);
let switchSeq = 0;
let selectSeq = 0;
const groups: HTMLElement[] = [];
setAppLanguage(langActive);

export function t(key: string, vars?: object): string {
  return translate(langActive, key, vars);
}

function setFirstText(el: Element | null, text: string): void {
  if (!el) return;
  if (el.childNodes && typeof el.childNodes[Symbol.iterator] === 'function') {
    for (const n of el.childNodes) {
      if (n.nodeType === 3) { n.nodeValue = text; return; }
    }
  }
  if (typeof el.prepend === 'function' && typeof document !== 'undefined' && typeof document.createTextNode === 'function') {
    el.prepend(document.createTextNode(text));
  } else {
    el.textContent = text;
  }
}

function applyNavLanguage() {
  const nav = $('header.top .nav');
  if (nav) nav.setAttribute('aria-label', t('nav.aria'));
  for (const screen of SCREENS) {
    if (screen.shortTitleKey && screen.titleKey) {
      const longEl = $(`.nav .tab[data-view="${screen.id}"] .long`);
      if (longEl) longEl.textContent = t(screen.titleKey);
      const shortEl = $(`.nav .tab[data-view="${screen.id}"] .short`);
      if (shortEl) shortEl.textContent = t(screen.shortTitleKey);
      const moreEl = $(`#plus-pop .more-item[data-view="${screen.id}"]`);
      if (moreEl) setFirstText(moreEl, t(screen.titleKey));
    } else if (screen.titleKey) {
      if (screen.nav) {
        const btn = $(`.nav .tab[data-view="${screen.id}"]`);
        if (btn) setFirstText(btn, t(screen.titleKey));
      }
      if (screen.more) {
        const pItem = $(`#plus-pop .more-item[data-view="${screen.id}"]`);
        if (pItem) setFirstText(pItem, t(screen.titleKey));
      }
    }
    if (screen.ariaKey) {
      const viewEl = $(`#view-${screen.id}`);
      if (viewEl) viewEl.setAttribute('aria-label', t(screen.ariaKey));
    }
  }
  const moreBtn = $('#plus-btn');
  if (moreBtn) setFirstText(moreBtn, t('nav.plus'));
  const popMore = $('#plus-pop');
  if (popMore) popMore.setAttribute('aria-label', t('nav.plus_aria'));
  const menuBtnBottom = $('#menu-btn-bottom');
  if (menuBtnBottom) {
    setFirstText(menuBtnBottom, t('nav.menu'));
    menuBtnBottom.title = t('nav.options_title');
  }
}

function applyLockLanguage() {
  const lockTitle = $('#lock-form .lock-title');
  if (lockTitle) lockTitle.textContent = t('lock.title');
  const lockPk = $('#lock-passkey');
  if (lockPk) lockPk.textContent = t('lock.passkey');
  const lockLogin = $('#lock-login');
  if (lockLogin) {
    lockLogin.placeholder = t('lock.email_placeholder');
    lockLogin.setAttribute('aria-label', t('lock.email_aria'));
  }
  const lockCode = $('#lock-code');
  if (lockCode) {
    lockCode.placeholder = t('lock.code_placeholder');
    lockCode.setAttribute('aria-label', t('lock.code_aria'));
  }
  const lockGo = $('#lock-go');
  if (lockGo) lockGo.textContent = t('lock.submit');
  const lockInv = $('.lock-invitation');
  if (lockInv) lockInv.textContent = t('lock.have_invitation');
}

function applySetupLanguage() {
  const setupTitle = $('#setup-form .lock-title');
  if (setupTitle) setupTitle.textContent = t('setup.title');
  const setupFields = [
    ['#setup-name', 'setup.name'], ['#setup-email', 'setup.email'], ['#setup-login', 'setup.login'],
    ['#setup-code', 'setup.code'], ['#setup-code2', 'setup.code2'],
  ];
  for (const [sel, key] of setupFields) {
    const el = $(sel);
    if (el) { el.placeholder = t(key); el.setAttribute('aria-label', t(key)); }
  }
  const setupHint = $('#setup-code-hint');
  if (setupHint) setupHint.textContent = t('setup.code_hint');
  const setupGo = $('#setup-go');
  if (setupGo) setupGo.textContent = t('setup.submit');
}

function applyAccessLinkLanguage() {
  const texts = [
    ['#access-form .lock-title', 'access.title'], ['#access-go', 'access.submit'],
    ['#access-back', 'access.back'],
  ];
  for (const [sel, key] of texts) {
    const el = $(sel);
    if (el) el.textContent = t(key);
  }
  for (const [sel, key] of [['#access-code', 'access.code'], ['#access-code2', 'access.code2']]) {
    const el = $(sel);
    if (el) { el.placeholder = t(key); el.setAttribute('aria-label', t(key)); }
  }
}

function applyMenuLanguage() {
  const menuBtn = $('#menu-btn');
  if (menuBtn) menuBtn.title = t('nav.options_title');
  const nameBtnMenu = $('#menu-btn .menu-btn-name');
  if (nameBtnMenu) nameBtnMenu.textContent = t('nav.options');
  const entryList: [string, string, string][] = [
    ['.menu-item[data-view="personnes"]', 'menu.personnes', 'menu.personnes_aide'],
    ...SCREENS.flatMap((s) => (s.menu && s.titleKey && s.helpKey
      ? [[`.menu-item[data-view="${s.id}"]`, s.titleKey, s.helpKey] as [string, string, string]] : [])),
    ['.menu-item[data-view="telemetrie"]', 'menu.telemetrie', 'menu.telemetrie_aide'],
    ['#lock-btn', 'menu.lock', 'menu.lock_aide'],
  ];
  for (const [sel, nameK, helpK] of entryList) {
    const item = $(sel, $('#menu-pop'));
    if (!item) continue;
    const name = $('.menu-name', item);
    const help = $('.menu-help', item);
    if (name) name.textContent = t(nameK);
    if (help) help.textContent = t(helpK);
  }
  const lockBtn = $('#lock-btn');
  if (lockBtn) lockBtn.title = t('menu.lock_title');
  const footer = $('#menu-pop .menu-footer');
  if (footer) {
    const kbd = $('kbd', footer);
    if (kbd) kbd.textContent = t('menu.esc');
    if (footer.childNodes && typeof footer.childNodes[Symbol.iterator] === 'function') {
      for (const n of footer.childNodes) {
        if (n.nodeType === 3) { n.nodeValue = t('menu.close'); break; }
      }
    }
  }
}

function applyThreadsLanguage() {
  const fTitle = $('#view-threads .section-title');
  if (fTitle) fTitle.textContent = t('threads.title');
  const fMap = { ouverts: 'threads.open', clos: 'threads.closed', tous: 'threads.state_all' };
  for (const [k, key] of Object.entries(fMap)) {
    const b = $(`#thread-filters .chip[data-filter="${k}"]`);
    if (b) b.textContent = t(key);
  }
  const sMap = { tous: 'threads.scope_all', perso: 'threads.scope_personal', partages: 'threads.scope_shared' };
  for (const [k, key] of Object.entries(sMap)) {
    const b = $(`#thread-scope .chip[data-scope="${k}"]`);
    if (b) b.textContent = t(key);
  }
  const nfBtn = $('#view-threads .nf-button');
  if (nfBtn) { nfBtn.textContent = t('threads.new_btn'); nfBtn.title = t('threads.new_title'); }
}

function applyNetworkLanguage() {
  const ovSess = $('#ov-sessions .panel-title');
  if (ovSess) setFirstText(ovSess, t('network.sessions') + ' ');
  const ovDrawer = $('#ov-drawer .panel-title');
  if (ovDrawer) setFirstText(ovDrawer, t('network.drawer_title') + ' ');
  const ovClose = $('#ov-drawer-close');
  if (ovClose) ovClose.setAttribute('aria-label', t('network.close'));
  const emptyThread = $('#thread-vide');
  if (emptyThread) emptyThread.textContent = t('threads.choose');
}

function applyShellLanguage() {
  const arias = [
    ['#activite-pop', 'shell.activity_now'], ['#releve-auto-pop', 'shell.auto_handoff'],
    ['#ov-periods', 'shell.period_shown'], ['#forfaits-conso', 'shell.quotas'],
  ];
  for (const [sel, key] of arias) {
    const el = $(sel);
    if (el) el.setAttribute('aria-label', t(key));
  }
  const emptyClean = $('#net-sessions-body .empty');
  if (emptyClean) emptyClean.textContent = t('shell.drawer_empty');
}

function applyLanguageGroups() {
  const label = t('menu.language');
  for (const g of groups) {
    const title = $('.menu-theme-t', g);
    if (title) title.textContent = label;
    g.setAttribute('aria-label', label);
    const select = g.querySelector('select.menu-lang-select') as HTMLSelectElement | null;
    if (select) {
      select.setAttribute('aria-label', label);
      select.value = langActive;
    }
  }
}

export function applyLanguageDom() {
  if (typeof document === 'undefined') return;
  document.documentElement.lang = langActive;
  applyLockLanguage();
  applySetupLanguage();
  applyAccessLinkLanguage();
  applyNavLanguage();
  applyMenuLanguage();
  applyThreadsLanguage();
  applyNetworkLanguage();
  applyShellLanguage();
  applyLanguageGroups();
}

function commitLanguage(next: string, emit: boolean): void {
  const before = langActive;
  langActive = next;
  setAppLanguage(langActive);
  applyLanguageDom();
  if (emit && langActive !== before && typeof dispatchEvent === 'function') {
    dispatchEvent(new CustomEvent('odea:lang', { detail: { lang: langActive } }));
  }
}

function refresh(emit: boolean): Promise<void> {
  const seq = ++switchSeq;
  const next = effectiveLanguage(storedChoice, typeof navigator !== 'undefined' ? navigator.language : null, serverLang);
  if (isLanguageLoaded(next)) {
    commitLanguage(next, emit);
    return Promise.resolve();
  }
  return loadLanguage(next).then(() => {
    if (seq !== switchSeq) return;
    commitLanguage(next, emit);
  });
}

export async function initLanguage(): Promise<string> {
  const seq = ++switchSeq;
  storedChoice = readLanguage(storage());
  const next = effectiveLanguage(storedChoice, typeof navigator !== 'undefined' ? navigator.language : null, serverLang);
  await loadLanguage(next);
  if (seq === switchSeq) {
    langActive = next;
    setAppLanguage(langActive);
    applyLanguageDom();
    if (typeof dispatchEvent === 'function') {
      dispatchEvent(new CustomEvent('odea:lang', { detail: { lang: langActive } }));
    }
  }
  return langActive;
}

export function setLanguageServer(languageCode: unknown): Promise<void> {
  const n = normalizeLanguage(languageCode);
  if (n === serverLang) return Promise.resolve();
  serverLang = n;
  return refresh(true);
}

export function chooseLanguage(languageCode: unknown): Promise<void> {
  const n = normalizeLanguage(languageCode);
  if (!n) return Promise.resolve();
  storedChoice = n;
  writeLanguage(storage(), n);
  return refresh(true);
}

function selectChevron(): SVGSVGElement {
  const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
  svg.setAttribute('viewBox', '0 0 24 24');
  svg.setAttribute('aria-hidden', 'true');
  svg.setAttribute('class', 'menu-lang-chevron');
  const p = document.createElementNS('http://www.w3.org/2000/svg', 'path');
  p.setAttribute('d', 'm6 9 6 6 6-6');
  svg.appendChild(p);
  return svg;
}

export function languageGroup(): HTMLElement {
  const id = `menu-lang-select-${++selectSeq}`;
  const label = t('menu.language');
  const select = h('select', {
    id,
    class: 'menu-lang-select',
    'aria-label': label,
  }, ...LANGUAGE_REGISTRY.map((d) => h('option', { value: d.code, text: d.nativeName }))) as HTMLSelectElement;
  select.value = langActive;
  select.addEventListener('click', (ev: Event) => { ev.stopPropagation(); });
  select.addEventListener('change', () => { void chooseLanguage(select.value); });
  const g = h('div', { class: 'menu-theme menu-lang', role: 'group', 'aria-label': label },
    h('label', { class: 'menu-theme-t', for: id, text: label }),
    h('div', { class: 'menu-lang-wrap' }, select, selectChevron()));
  groups.push(g);
  applyLanguageDom();
  return g;
}

setOnFallbackLoaded(() => {
  applyLanguageDom();
  if (typeof dispatchEvent === 'function') {
    dispatchEvent(new CustomEvent('odea:lang', { detail: { lang: langActive } }));
  }
});

if (typeof addEventListener === 'function') {
  addEventListener('storage', (ev: StorageEvent) => {
    if (ev.key !== null && ev.key !== KEY) return;
    storedChoice = readLanguage(storage());
    void refresh(true);
  });
}
