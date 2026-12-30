import test from 'node:test';
import assert from 'node:assert/strict';
import { installDom } from './for-you-fake-dom.mjs';

test('the unsent remarks of a deck stand in the answer column, above its open button', async () => {
  const extraKeys = ['addEventListener', 'removeEventListener'];
  const saved = Object.fromEntries(extraKeys.map((k) => [k, Object.getOwnPropertyDescriptor(globalThis, k)]));
  const { dom, restore } = installDom();
  globalThis.window.addEventListener ??= () => {};
  globalThis.addEventListener ??= () => {};
  globalThis.removeEventListener ??= () => {};
  try {
    const { dressCard } = await import('../../../web/js/for-you/for-you-card-dress.ts');
    const article = dom.makeEl('article');
    article.classList.add('pt-card');
    const title = dom.makeEl('h2');
    title.classList.add('pt-ctitle');
    const body = dom.makeEl('div');
    body.classList.add('pt-cbody');
    const unsent = dom.makeEl('p');
    unsent.classList.add('pt-dk-unsent');
    const open = dom.makeEl('button');
    open.classList.add('pt-dk-open');
    article.appendChild(title);
    article.appendChild(body);
    article.appendChild(unsent);
    article.appendChild(open);
    dressCard(article, undefined);
    const side = article.querySelector('.pt-oc-side');
    assert.ok(side, 'the answer column exists');
    assert.equal(unsent.parentNode, side, 'the unsent remarks moved to the answer column');
    assert.equal(open.parentNode, side, 'the open button stays in the answer column');
    assert.equal(body.parentNode.classList.contains('pt-oc-text'), true, 'the text stays on the left');
  } finally {
    restore();
    for (const k of extraKeys) {
      if (saved[k]) Object.defineProperty(globalThis, k, saved[k]);
      else delete globalThis[k];
    }
  }
});
