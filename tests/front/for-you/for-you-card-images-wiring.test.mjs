// Card images on a fake DOM (#2360): span, row, second pass, failed image.
import nodeTest from 'node:test';
import assert from 'node:assert/strict';
import { installDom as installFakeDom } from './for-you-fake-dom.mjs';

let dressCard;

function installDom() {
  const installed = installFakeDom();
  globalThis.window ??= globalThis;
  globalThis.matchMedia ??= () => ({ matches: false, addEventListener() {}, removeEventListener() {} });
  globalThis.addEventListener ??= () => {};
  globalThis.removeEventListener ??= () => {};
  return installed;
}

function test(name, fn) {
  return nodeTest(name, async (t) => {
    const extraKeys = ['matchMedia', 'addEventListener', 'removeEventListener'];
    const saved = Object.fromEntries(extraKeys.map((k) => [k, Object.getOwnPropertyDescriptor(globalThis, k)]));
    const { restore } = installDom();
    ({ dressCard } = await import('../../../web/js/for-you/for-you-card-dress.ts'));
    try {
      return await fn(t);
    } finally {
      restore();
      for (const k of extraKeys) {
        if (saved[k]) Object.defineProperty(globalThis, k, saved[k]);
        else delete globalThis[k];
      }
    }
  });
}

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

function paragraphCard(dom, parts) {
  const card = dom.makeEl('article');
  card.classList.add('pt-card');
  const body = dom.makeEl('div');
  body.classList.add('pt-cbody');
  const para = dom.makeEl('p');
  const imgs = [];
  for (const part of parts) {
    if (part === 'img') {
      const img = dom.makeEl('img');
      img.classList.add('msg-img');
      img.setAttribute('src', `/img/${imgs.length}.png`);
      para.appendChild(img);
      imgs.push(img);
    } else if (part === 'br') {
      para.appendChild(dom.makeEl('br'));
    } else if (part.startsWith('text:')) {
      para.appendChild(dom.createTextNode(part.slice(5)));
    } else {
      para.appendChild(dom.createTextNode(' '));
    }
  }
  body.appendChild(para);
  card.appendChild(body);
  return { card, para, imgs };
}

test('two images separated by a space share one row, and nothing else stays between them', () => {
  const { dom, restore } = installDom();
  try {
    const { card, para, imgs } = paragraphCard(dom, ['img', ' ', 'img']);
    dressCard(card, undefined);
    const rows = card.querySelectorAll('.pt-img-row');
    assert.equal(rows.length, 1, 'one row for the pair');
    assert.equal(rows[0].parentNode, para);
    assert.deepEqual(rows[0].children.map((c) => c.classList.contains('pt-fr-img')), [true, true]);
    assert.equal(para.children.filter((c) => c.nodeType === 3 && !c.textContent.trim()).length, 0, 'the space is gone');
    assert.equal(imgs[0].parentElement.parentNode, rows[0]);
  } finally {
    restore();
  }
});

test('two images separated by a line break share one row, the break is removed', () => {
  const { dom, restore } = installDom();
  try {
    const { card, para } = paragraphCard(dom, ['img', 'br', 'img']);
    dressCard(card, undefined);
    const rows = card.querySelectorAll('.pt-img-row');
    assert.equal(rows.length, 1);
    assert.equal(para.children.filter((c) => c.tagName === 'BR').length, 0, 'no line break between the images');
    assert.equal(rows[0].children.length, 2);
  } finally {
    restore();
  }
});

test('a second pass does not nest the row or move its images out', () => {
  const { dom, restore } = installDom();
  try {
    const { card } = paragraphCard(dom, ['img', ' ', 'img']);
    dressCard(card, undefined);
    dressCard(card, undefined);
    assert.equal(card.querySelectorAll('.pt-img-row').length, 1);
    assert.equal(card.querySelectorAll('.pt-img-row .pt-img-row').length, 0);
    assert.equal(card.querySelector('.pt-img-row').children.filter((c) => c.classList.contains('pt-fr-img')).length, 2);
  } finally {
    restore();
  }
});

test('a single image makes no row, a failed image in a pair stays in its cell', () => {
  const { dom, restore } = installDom();
  try {
    const alone = paragraphCard(dom, ['img']);
    dressCard(alone.card, undefined);
    assert.equal(alone.card.querySelectorAll('.pt-img-row').length, 0);
    const pair = paragraphCard(dom, ['img', ' ', 'img']);
    dressCard(pair.card, undefined);
    pair.imgs[1].dispatchEvent({ type: 'error' });
    const row = pair.card.querySelector('.pt-img-row');
    assert.equal(row.children.length, 2);
    assert.equal(row.children[1].classList.contains('pt-img-missing'), true);
  } finally {
    restore();
  }
});

test('words between two images are kept, and the images are not put in a row', () => {
  const { dom, restore } = installDom();
  try {
    const { card, para } = paragraphCard(dom, ['img', 'text:Voir ci-dessous', 'img']);
    dressCard(card, undefined);
    assert.equal(card.querySelectorAll('.pt-img-row').length, 0);
    assert.equal(para.textContent.includes('Voir ci-dessous'), true, 'the words stay in the paragraph');
  } finally {
    restore();
  }
});
