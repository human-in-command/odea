import assert from 'node:assert/strict';
import test from 'node:test';

class MockNode {
  constructor() {
    this.children = [];
    this._textContent = '';
  }

  get textContent() {
    if (this.nodeType === 3) return this._textContent;
    return this._textContent + this.children.map((ch) => ch.textContent).join('');
  }

  set textContent(value) {
    this._textContent = String(value);
    this.children = [];
  }

  appendChild(child) {
    this.children.push(child);
    return child;
  }
}

function makeMockElement(tag) {
  const el = new MockNode();
  el.nodeType = 1;
  el.tagName = tag.toUpperCase();
  el.attrs = {};
  el.dataset = {};
  el.className = '';
  el.setAttribute = (k, v) => { el.attrs[k] = String(v); };
  el.addEventListener = () => {};
  return el;
}

function withMockDom(fn) {
  const prevDoc = globalThis.document;
  const prevNode = globalThis.Node;
  globalThis.Node = MockNode;
  globalThis.document = {
    querySelector: () => null,
    querySelectorAll: () => [],
    createElement: (tag) => makeMockElement(tag),
    createTextNode: (text) => Object.assign(new MockNode(), { nodeType: 3, textContent: String(text) }),
  };
  return Promise.resolve().then(fn).finally(() => {
    if (prevDoc === undefined) delete globalThis.document;
    else globalThis.document = prevDoc;
    if (prevNode === undefined) delete globalThis.Node;
    else globalThis.Node = prevNode;
  });
}

const { appendAll } = await withMockDom(() => import('../../../web/js/core/core-dom.js'));
const { errorBox } = await withMockDom(() => import('../../../web/js/core/core.js'));

test('appendAll inserts primitives as text nodes and keeps element nodes', async () => {
  await withMockDom(() => {
    const host = makeMockElement('div');
    const child = makeMockElement('span');
    child.textContent = 'ok';
    appendAll(host, [null, undefined, false, '<img src=x onerror=alert(1)>', 42, [child, 'tail']]);

    assert.equal(host.children.length, 4);
    assert.equal(host.children[0].nodeType, 3);
    assert.equal(host.children[0].textContent, '<img src=x onerror=alert(1)>');
    assert.equal(host.children[1].nodeType, 3);
    assert.equal(host.children[1].textContent, '42');
    assert.equal(host.children[2], child);
    assert.equal(host.children[3].nodeType, 3);
    assert.equal(host.children[3].textContent, 'tail');
  });
});

test('errorBox renders error message and guidance strictly as text', async () => {
  await withMockDom(() => {
    const boxFromError = errorBox(new Error('<svg onload=alert(1)>'));
    assert.equal(boxFromError.tagName, 'DIV');
    assert.equal(boxFromError.className, 'error-line');
    assert.equal(boxFromError.attrs.role, 'alert');
    assert.equal(boxFromError.children.length, 0);
    assert.equal(boxFromError.textContent, '<svg onload=alert(1)>');

    const boxWithGuidance = errorBox({
      body: {
        why: '<b>why</b>',
        what_to_do: '<i>what to do</i>',
      },
    });
    assert.equal(boxWithGuidance.children.length, 1);
    assert.equal(boxWithGuidance.children[0].tagName, 'DIV');
    assert.equal(boxWithGuidance.children[0].className, 'faint');
    assert.equal(boxWithGuidance.children[0].textContent, '<i>what to do</i>');
    assert.equal(boxWithGuidance.textContent, '<b>why</b><i>what to do</i>');
  });
});
