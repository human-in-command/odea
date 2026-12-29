import assert from 'node:assert/strict';
import { test } from 'node:test';

import {
  DICT,
  LANGUAGE_REGISTRY,
  createI18nEngine,
  currentAppLanguage,
  loadLanguage,
  setAppLanguage,
  unloadCatalogs,
} from '../../../web/js/i18n/i18n-pure.ts';
import * as F from '../../../web/js/core/formats-pure.ts';

test('opening Odea loads only one language and fetches English fallback only when a key is missing', async () => {
  const calls = { en: 0, fr: 0, de: 0 };
  let fallbackNotified = 0;
  const engine = createI18nEngine([
    {
      code: 'en',
      locale: 'en-US',
      nativeName: 'English',
      load: async () => {
        calls.en += 1;
        return { 'nav.home': 'Home', 'only.en': 'English fallback {v}' };
      },
    },
    {
      code: 'fr',
      locale: 'fr-FR',
      nativeName: 'Français',
      load: async () => {
        calls.fr += 1;
        return { 'nav.home': 'Accueil' };
      },
    },
    {
      code: 'de',
      locale: 'de-DE',
      nativeName: 'Deutsch',
      load: async () => {
        calls.de += 1;
        return { 'nav.home': 'Start' };
      },
    },
  ], {
    defaultLanguage: 'fr',
    fallbackLanguage: 'en',
    onFallbackLoaded: () => { fallbackNotified += 1; },
  });

  engine.setAppLanguage('fr');
  assert.equal(engine.tp('nav.home'), 'nav.home');
  assert.equal(engine.tn('f', 2), 'f_other');
  await engine.whenFallbackReady();
  assert.deepEqual(calls, { en: 0, fr: 0, de: 0 });
  assert.equal(engine.isLanguageLoaded('en'), false);

  const present = await engine.translateWithFallback('fr', 'nav.home');
  assert.equal(present, 'Accueil');
  assert.deepEqual(calls, { en: 0, fr: 1, de: 0 });
  assert.equal(engine.isLanguageLoaded('fr'), true);
  assert.equal(engine.isLanguageLoaded('en'), false);
  assert.equal(engine.tp('nav.home'), 'Accueil');
  assert.deepEqual(calls, { en: 0, fr: 1, de: 0 });

  assert.equal(engine.tp('only.en', { v: 7 }), 'only.en');
  await engine.whenFallbackReady();
  assert.deepEqual(calls, { en: 1, fr: 1, de: 0 });
  assert.equal(fallbackNotified, 1);
  assert.equal(engine.tp('only.en', { v: 7 }), 'English fallback 7');

  const resolved = await engine.translateWithFallback('fr', 'only.en', { v: 9 });
  assert.equal(resolved, 'English fallback 9');
  assert.deepEqual(calls, { en: 1, fr: 1, de: 0 });
});

test('a new language joins with its texts and one single registry entry, with no engine change', async () => {
  const loaded = [];
  const customRegistry = [
    ...LANGUAGE_REGISTRY,
    {
      code: 'zh-Hans',
      locale: 'zh-Hans-CN',
      nativeName: '简体中文',
      load: async () => {
        loaded.push('zh-Hans');
        return { 'nav.pourtoi': '为你', 'items_other': '{n} 项' };
      },
    },
    {
      code: 'zh-Hant',
      locale: 'zh-Hant-TW',
      nativeName: '繁體中文',
      load: async () => {
        loaded.push('zh-Hant');
        return { 'nav.pourtoi': '為你', 'items_other': '{n} 項' };
      },
    },
    {
      code: 'pt-BR',
      locale: 'pt-BR',
      nativeName: 'Português (Brasil)',
      load: async () => {
        loaded.push('pt-BR');
        return { 'nav.pourtoi': 'Para você', 'items_one': '{n} item', 'items_many': '{n} itens' };
      },
    },
  ];
  const engine = createI18nEngine(customRegistry, { defaultLanguage: 'en', fallbackLanguage: 'en' });

  assert.equal(engine.normalizeLanguage('zh-Hans'), 'zh-Hans');
  assert.equal(engine.normalizeLanguage('zh_hans_cn'), 'zh-Hans');
  assert.equal(engine.normalizeLanguage('zh-CN'), 'zh-Hans');
  assert.equal(engine.normalizeLanguage('zh-Hant-TW'), 'zh-Hant');
  assert.equal(engine.normalizeLanguage('zh-TW'), 'zh-Hant');
  assert.equal(engine.normalizeLanguage('zh-HK'), 'zh-Hant');
  assert.equal(engine.normalizeLanguage('pt_br'), 'pt-BR');
  assert.equal(engine.normalizeLanguage('pt-PT'), 'pt-BR');
  assert.equal(engine.normalizeLanguage('pt'), 'pt-BR');
  assert.equal(engine.normalizeLanguage('xx-INVALID-!!!'), null);

  assert.equal(engine.effectiveLanguage(null, 'zh-CN', 'en'), 'zh-Hans');
  assert.equal(engine.effectiveLanguage(null, 'en-US', 'pt-BR'), 'pt-BR');

  await engine.loadLanguage('zh-Hans');
  engine.setAppLanguage('zh-Hans');
  assert.deepEqual(loaded, ['zh-Hans']);
  assert.equal(engine.languageLocale(), 'zh-Hans-CN');
  assert.equal(engine.labels['zh-Hans'], '简体中文');
  assert.equal(engine.tp('nav.pourtoi'), '为你');
  assert.equal(engine.tn('items', 0), '0 项');
  assert.equal(engine.tn('items', 1), '1 项');
  assert.equal(engine.tn('items', 5), '5 项');

  const fallbackText = await engine.translateWithFallback('zh-Hans', 'menu.language');
  assert.equal(fallbackText, 'Language');
});

test('Intl.PluralRules drives plurals across English, French, Russian, Ukrainian and Japanese', async () => {
  const engine = createI18nEngine([
    {
      code: 'en',
      locale: 'en-US',
      nativeName: 'English',
      load: async () => ({ 'f_one': '{n} file', 'f_many': '{n} files' }),
    },
    {
      code: 'fr',
      locale: 'fr-FR',
      nativeName: 'Français',
      load: async () => ({ 'f_one': '{n} fichier', 'f_many': '{n} fichiers' }),
    },
    {
      code: 'ru',
      locale: 'ru-RU',
      nativeName: 'Русский',
      load: async () => ({
        'f_one': '{n} файл',
        'f_few': '{n} файла',
        'f_many': '{n} файлов',
        'f_other': '{n} файла (дробн.)',
      }),
    },
    {
      code: 'uk',
      locale: 'uk-UA',
      nativeName: 'Українська',
      load: async () => ({
        'f_one': '{n} файл',
        'f_few': '{n} файли',
        'f_many': '{n} файлів',
        'f_other': '{n} файлу',
      }),
    },
    {
      code: 'ja',
      locale: 'ja-JP',
      nativeName: '日本語',
      load: async () => ({ 'f_other': '{n}件' }),
    },
  ], { defaultLanguage: 'en', fallbackLanguage: 'en' });

  for (const code of ['en', 'fr', 'ru', 'uk', 'ja']) await engine.loadLanguage(code);

  assert.equal(engine.translatePlural('en', 'f', 0), '0 files');
  assert.equal(engine.translatePlural('en', 'f', 1), '1 file');
  assert.equal(engine.translatePlural('en', 'f', 2), '2 files');

  assert.equal(engine.translatePlural('fr', 'f', 0), '0 fichier');
  assert.equal(engine.translatePlural('fr', 'f', 1), '1 fichier');
  assert.equal(engine.translatePlural('fr', 'f', 2), '2 fichiers');

  assert.equal(engine.translatePlural('ru', 'f', 1), '1 файл');
  assert.equal(engine.translatePlural('ru', 'f', 21), '21 файл');
  assert.equal(engine.translatePlural('ru', 'f', 2), '2 файла');
  assert.equal(engine.translatePlural('ru', 'f', 22), '22 файла');
  assert.equal(engine.translatePlural('ru', 'f', 0), '0 файлов');
  assert.equal(engine.translatePlural('ru', 'f', 5), '5 файлов');
  assert.equal(engine.translatePlural('ru', 'f', 11), '11 файлов');
  assert.equal(engine.translatePlural('ru', 'f', 1.5), '1.5 файла (дробн.)');

  assert.equal(engine.translatePlural('uk', 'f', 1), '1 файл');
  assert.equal(engine.translatePlural('uk', 'f', 3), '3 файли');
  assert.equal(engine.translatePlural('uk', 'f', 5), '5 файлів');

  assert.equal(engine.translatePlural('ja', 'f', 0), '0件');
  assert.equal(engine.translatePlural('ja', 'f', 1), '1件');
  assert.equal(engine.translatePlural('ja', 'f', 9), '9件');
});

test('Intl formats and collation use the active locale without language-specific branches', () => {
  const prev = currentAppLanguage();
  try {
    setAppLanguage('fr');
    assert.equal(F.decimalMark('12.5'), '12,5');
    assert.equal(F.formatFixedDecimal(3, 1), '3,0');
    assert.equal(F.formatPercent(12.5, 1), '12,5 %');
    assert.equal(F.formatUsd(1234), '1 234 $');
    assert.ok(F.compareText('école', 'fleur', { sensitivity: 'base' }) < 0);
    assert.ok(F.compareText('item2', 'item10', { numeric: true }) < 0);

    setAppLanguage('en');
    assert.equal(F.decimalMark('12.5'), '12.5');
    assert.equal(F.formatFixedDecimal(3, 1), '3.0');
    assert.equal(F.formatPercent(12.5, 1), '12.5%');
    assert.equal(F.formatUsd(1234), '$1,234');
  } finally {
    setAppLanguage(prev);
  }
});

function createSelectDom() {
  const listeners = new Map();
  class FakeEl {
    constructor(tag) {
      this.tagName = tag.toUpperCase();
      this.attrs = {};
      this.dataset = {};
      this.children = [];
      this.childNodes = this.children;
      this.nodeType = 1;
      this.className = '';
      this.value = '';
      this.text = '';
      this.events = new Map();
      this.classList = { toggle() {}, add() {}, remove() {}, contains: () => false };
    }
    set textContent(v) { this.text = String(v); }
    get textContent() { return this.text || this.children.map((c) => c.textContent).join(''); }
    setAttribute(k, v) { this.attrs[k] = String(v); if (k === 'class') this.className = String(v); if (k === 'value') this.value = String(v); }
    getAttribute(k) { return this.attrs[k] ?? null; }
    appendChild(c) { this.children.push(c); return c; }
    append(...xs) { for (const x of xs) if (x != null) this.children.push(x); }
    addEventListener(type, fn) {
      if (!this.events.has(type)) this.events.set(type, []);
      this.events.get(type).push(fn);
    }
    dispatch(type, ev = {}) {
      for (const fn of this.events.get(type) || []) fn(ev);
    }
    querySelector(sel) {
      const walk = (node) => {
        for (const c of node.children) {
          if (sel === '.menu-theme-t' && c.className.includes('menu-theme-t')) return c;
          if (sel === 'select.menu-lang-select' && c.tagName === 'SELECT') return c;
          if (sel === '.seg' && c.className.includes('seg')) return c;
          const hit = walk(c);
          if (hit) return hit;
        }
        return null;
      };
      return walk(this);
    }
    querySelectorAll(sel) {
      const out = [];
      const walk = (node) => {
        for (const c of node.children) {
          if (sel === 'option' && c.tagName === 'OPTION') out.push(c);
          if (sel === '[data-affichage]' && c.dataset && 'affichage' in c.dataset) out.push(c);
          walk(c);
        }
      };
      walk(this);
      return out;
    }
  }
  const storageMap = new Map();
  const dispatched = [];
  const prevWin = globalThis.window;
  const prevDoc = globalThis.document;
  const prevNode = globalThis.Node;
  const prevDispatch = globalThis.dispatchEvent;
  const prevAddListener = globalThis.addEventListener;
  const prevCustomEvent = globalThis.CustomEvent;
  const prevFetch = globalThis.fetch;
  const prevNav = Object.getOwnPropertyDescriptor(globalThis, 'navigator');

  const docEl = new FakeEl('html');
  globalThis.Node = FakeEl;
  globalThis.document = {
    documentElement: docEl,
    createElement: (tag) => new FakeEl(tag),
    createElementNS: (_ns, tag) => new FakeEl(tag),
    createTextNode: (t) => ({ nodeType: 3, nodeValue: t, textContent: t }),
    querySelector: () => null,
    querySelectorAll: () => [],
  };
  globalThis.window = {
    localStorage: {
      getItem: (k) => (storageMap.has(k) ? storageMap.get(k) : null),
      setItem: (k, v) => storageMap.set(k, v),
      removeItem: (k) => storageMap.delete(k),
    },
  };
  globalThis.CustomEvent = class { constructor(type, init) { this.type = type; this.detail = init?.detail; } };
  globalThis.addEventListener = (type, fn) => {
    if (!listeners.has(type)) listeners.set(type, []);
    listeners.get(type).push(fn);
  };
  globalThis.dispatchEvent = (ev) => {
    dispatched.push(ev);
    for (const fn of listeners.get(ev.type) || []) fn(ev);
    return true;
  };
  globalThis.fetch = async () => ({ ok: true, status: 200, json: async () => ({ display: 'inline' }), text: async () => '{"display":"inline"}' });
  Object.defineProperty(globalThis, 'navigator', { value: { language: 'fr-FR' }, configurable: true });

  return {
    docEl,
    storageMap,
    dispatched,
    restore() {
      globalThis.window = prevWin;
      globalThis.document = prevDoc;
      globalThis.Node = prevNode;
      globalThis.dispatchEvent = prevDispatch;
      globalThis.addEventListener = prevAddListener;
      globalThis.CustomEvent = prevCustomEvent;
      globalThis.fetch = prevFetch;
      if (prevNav) Object.defineProperty(globalThis, 'navigator', prevNav);
      else delete globalThis.navigator;
    },
  };
}

test('initLanguage loads only the active language and languageGroup renders an accessible list selector', async () => {
  const dom = createSelectDom();
  const prevLang = currentAppLanguage();
  try {
    const i18n = await import('../../../web/js/i18n/i18n.ts');
    const { displayGroup } = await import('../../../web/js/attachments/attachments-composer.ts');
    unloadCatalogs();
    const active = await i18n.initLanguage();
    assert.equal(active, 'fr');
    assert.deepEqual(Object.keys(DICT), ['fr']);
    assert.equal(dom.docEl.lang, 'fr');

    const group = i18n.languageGroup();
    const display = displayGroup();
    assert.equal(display.getAttribute('aria-label'), 'Pièces dans le fil');
    assert.equal(display.querySelector('.menu-theme-t').textContent, 'Pièces dans le fil');
    assert.deepEqual(display.querySelectorAll('[data-affichage]').map((b) => b.textContent), ['En ligne', 'En grand']);

    const label = group.querySelector('.menu-theme-t');
    const select = group.querySelector('select.menu-lang-select');
    assert.ok(label && select);
    assert.equal(label.tagName, 'LABEL');
    assert.equal(label.getAttribute('for'), select.getAttribute('id'));
    assert.equal(select.getAttribute('aria-label'), 'Langue');
    assert.equal(select.value, 'fr');

    const options = select.querySelectorAll('option').map((o) => [o.value, o.textContent]);
    assert.deepEqual(options, LANGUAGE_REGISTRY.map((d) => [d.code, d.nativeName]));

    let stopped = 0;
    select.dispatch('click', { stopPropagation: () => { stopped += 1; } });
    assert.equal(stopped, 1);

    dom.dispatched.length = 0;
    select.value = 'en';
    select.dispatch('change');
    await new Promise((r) => setTimeout(r, 20));
    assert.equal(dom.docEl.lang, 'en');
    assert.equal(dom.storageMap.get('odea.lang'), 'en');
    assert.equal(select.getAttribute('aria-label'), 'Language');
    assert.equal(dom.dispatched.some((e) => e.type === 'odea:lang' && e.detail?.lang === 'en'), true);
    assert.equal(display.getAttribute('aria-label'), 'Attachments in thread');
    assert.equal(display.title, 'How your images and files appear in the thread when you send them');
    assert.equal(display.querySelector('.menu-theme-t').textContent, 'Attachments in thread');
    assert.equal(display.querySelector('.seg').getAttribute('aria-label'), 'Attachments in thread');
    assert.deepEqual(display.querySelectorAll('[data-affichage]').map((b) => b.textContent), ['Inline', 'Expanded']);
    assert.deepEqual(Object.keys(DICT).sort(), ['en', 'fr']);
  } finally {
    await Promise.all(LANGUAGE_REGISTRY.map((d) => loadLanguage(d.code)));
    setAppLanguage(prevLang);
    dom.restore();
  }
});
