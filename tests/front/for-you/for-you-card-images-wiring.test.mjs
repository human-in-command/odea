// Images of a "For You" question, wired on the card (#2360): two images of one paragraph are
// "half" and wrapped in `.pt-fr-img` carrying the same span; a second pass keeps that span; a
// failed image replaces its whole wrapper. Fake DOM, the functions of `for-you-card.js` drawn.
//   TZ=UTC node --test tests/front/for-you/for-you-card-images-wiring.test.mjs
import test from 'node:test';
import assert from 'node:assert/strict';
import { installDom } from './for-you-fake-dom.mjs';

/** A card with one paragraph holding the given number of images, as the question renders them. */
function questionCard(dom, count) {
  const card = dom.makeEl('article');
  card.classList.add('pt-card');
  const body = dom.makeEl('div');
  body.classList.add('pt-cbody');
  const para = dom.makeEl('p');
  const imgs = [];
  for (let i = 0; i < count; i++) {
    const img = dom.makeEl('img');
    img.classList.add('msg-img');
    img.setAttribute('src', `/img/${i}.png`);
    para.appendChild(img);
    imgs.push(img);
  }
  body.appendChild(para);
  card.appendChild(body);
  return { card, body, imgs };
}

globalThis.window ??= globalThis;
globalThis.matchMedia ??= () => ({ matches: false, addEventListener() {}, removeEventListener() {} });
globalThis.addEventListener ??= () => {};
globalThis.removeEventListener ??= () => {};
const { dressCard } = await import('../../../web/js/for-you/for-you-card.js');

test('two images of one paragraph are "half" and each sits in a wrapper of the same span', () => {
  const { dom, restore } = installDom();
  try {
    const { card, imgs } = questionCard(dom, 2);
    dressCard(card, undefined);
    for (const img of imgs) {
      assert.equal(img.dataset.span, 'half');
      assert.equal(img.parentElement.classList.contains('pt-fr-img'), true);
      assert.equal(img.parentElement.dataset.span, 'half');
    }
  } finally {
    restore();
  }
});

test('a second pass keeps the span of an image already wrapped, instead of counting the wrapper alone', () => {
  const { dom, restore } = installDom();
  try {
    const { card, imgs } = questionCard(dom, 2);
    dressCard(card, undefined);
    dressCard(card, undefined);
    for (const img of imgs) {
      assert.equal(img.dataset.span, 'half');
      assert.equal(img.parentElement.dataset.span, 'half');
    }
  } finally {
    restore();
  }
});

test('a single image is "full" and wrapped as full', () => {
  const { dom, restore } = installDom();
  try {
    const { card, imgs } = questionCard(dom, 1);
    dressCard(card, undefined);
    dressCard(card, undefined);
    assert.equal(imgs[0].dataset.span, 'full');
    assert.equal(imgs[0].parentElement.dataset.span, 'full');
  } finally {
    restore();
  }
});

test('an image that fails leaves its whole wrapper for the missing-image label', () => {
  const { dom, restore } = installDom();
  try {
    const { card, body, imgs } = questionCard(dom, 2);
    dressCard(card, undefined);
    const wrapper = imgs[0].parentElement;
    assert.equal(wrapper.classList.contains('pt-fr-img'), true);
    imgs[0].dispatchEvent({ type: 'error' });
    assert.equal(wrapper.parentNode, null, 'the wrapper is gone');
    const missing = body.querySelector('.pt-img-missing');
    assert.ok(missing, 'the label takes the place of the image');
    assert.equal(missing.dataset.span, 'half');
    assert.equal(body.querySelectorAll('.pt-fr-img').length, 1, 'the other image keeps its wrapper');
  } finally {
    restore();
  }
});
