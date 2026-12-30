import test from 'node:test';
import assert from 'node:assert/strict';
import { installDom } from './for-you-fake-dom.mjs';

test('the open permission that leaves the read says so beside the list', async () => {
  const extraKeys = ['matchMedia', 'addEventListener', 'Element', 'sessionStorage', 'fetch'];
  const saved = Object.fromEntries(extraKeys.map((k) => [k, Object.getOwnPropertyDescriptor(globalThis, k)]));
  const { dom, restore } = installDom();
  const wide = (q = '') => ({ matches: !String(q).includes('reduced'), addEventListener() {}, removeEventListener() {} });
  globalThis.window.matchMedia = wide;
  globalThis.matchMedia = wide;
  globalThis.window.addEventListener = () => {};
  globalThis.window.dispatchEvent = () => true;
  globalThis.addEventListener ??= () => {};
  globalThis.Element ??= globalThis.Node;
  globalThis.document.documentElement = { clientWidth: 1600 };
  globalThis.window.innerHeight = 900;
  globalThis.sessionStorage = { getItem: () => null, setItem() {} };
  globalThis.fetch = async () => new Response('{}', { status: 200, headers: { 'Content-Type': 'application/json' } });
  globalThis.Node.prototype.removeAttribute ??= function () {};
  const body = dom.makeEl('body');
  globalThis.document.querySelector = (s) => (s === '#app' ? dom.makeEl('div') : body.querySelector(s.replaceAll('#view-pourtoi', '.vp')));
  globalThis.document.querySelectorAll = (s) => body.querySelectorAll(s.replaceAll('#view-pourtoi', '.vp'));
  const { chooseLanguage } = await import('../../../web/js/i18n/i18n.ts');
  await chooseLanguage('en');
  try {
    const { ptState } = await import('../../../web/js/for-you/for-you-shared.ts');
    const { mountFrieze, refreshFrieze, forgetFrieze } = await import('../../../web/js/for-you/for-you-frieze.ts');
    const permission = { id: 7, type: 'permission_request', tool: 'Bash', command: 'ls', options: ['allow', 'deny'] };
    ptState.data = { questions: [], decks: [], permissions: [permission] };
    const view = dom.makeEl('div');
    view.id = 'view-pourtoi';
    view.className = 'on vp';
    const layout = dom.makeEl('div');
    layout.dataset = {};
    const main = dom.makeEl('div');
    main.className = 'pt-main';
    const zone = dom.makeEl('section');
    zone.className = 'pt-stack';
    main.appendChild(zone);
    layout.appendChild(main);
    view.appendChild(layout);
    body.appendChild(view);
    mountFrieze(layout, true);
    layout.querySelector('.p2-carousel-stage').isConnected = true;
    assert.ok(main.querySelector('.pt-fr-perm'), 'card');
    assert.equal(zone.hidden, true);
    ptState.data = { questions: [], decks: [], permissions: [] };
    refreshFrieze();
    assert.match(main.querySelector('.pt-fr-perm').textContent, /no longer waiting/);
    forgetFrieze();
  } finally {
    await chooseLanguage('fr');
    restore();
    for (const k of extraKeys) {
      if (saved[k]) Object.defineProperty(globalThis, k, saved[k]);
      else delete globalThis[k];
    }
  }
});
