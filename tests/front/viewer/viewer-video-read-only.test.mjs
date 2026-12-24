// The full-screen sequence of a deck that can no longer be written to (filed, closed thread,
// past round) has no choice pane, and still shows its videos: the player comes with the
// options of the viewer, not with the pane.
//
// COMMAND (from the repository root):
//   node --test tests/front/viewer/viewer-video-read-only.test.mjs

import test from 'node:test';
import assert from 'node:assert/strict';

class FakeNode {
  constructor(tag = '') { this.tagName = tag; this.children = []; this.className = ''; this.attributes = {}; }
  setAttribute(k, v) { this.attributes[k] = String(v); }
  appendChild(c) { this.children.push(c); return c; }
  append(...cs) { cs.forEach((c) => this.appendChild(c)); }
  querySelector(sel) {
    for (const c of this.children) {
      const found = c.tagName === sel ? c : c.querySelector && c.querySelector(sel);
      if (found) return found;
    }
    return null;
  }
}

test('a video is shown without the choice pane, with its first picture', async () => {
  const saved = { document: globalThis.document, Node: globalThis.Node, localStorage: globalThis.localStorage };
  globalThis.Node = FakeNode;
  globalThis.document = { createElement: (t) => new FakeNode(t), createTextNode: () => new FakeNode('#text'), addEventListener() {},
    querySelector: () => null, querySelectorAll: () => [], documentElement: new FakeNode('html') };
  try {
    const { showMedia } = await import('../../../web/js/viewer/viewer-media.js');
    const added = [];
    const video = new FakeNode('video');
    const V = {
      tid: 1, i: 0, list: [{ id: 7, name: 'v.mp4', type: 'video/mp4' }], A: null, videoBox: null,
      img: {}, root: { classList: { toggle() {} } }, pendingWait: {}, previousEntry: null,
      scene: { insertBefore: (node) => added.push(node) },
      opts: { player: () => video, miniature: (id) => `/thumb/${id}` },
    };
    showMedia(V, V.list[0], () => {});
    assert.equal(added.length, 1);
    assert.equal(V.videoBox.querySelector('video'), video);
    assert.equal(V.img.hidden, true);
    await new Promise((r) => setTimeout(r, 0));
    assert.equal(video.poster, '/thumb/7');
  } finally {
    for (const [k, v] of Object.entries(saved)) {
      if (v === undefined) delete globalThis[k];
      else globalThis[k] = v;
    }
  }
});
