import test from 'node:test';
import assert from 'node:assert/strict';
import { installDom } from '../for-you/for-you-fake-dom.mjs';

const { dom } = installDom();
globalThis.document.createDocumentFragment = () => dom.makeEl('#fragment');
globalThis.window.addEventListener ??= () => {};
globalThis.addEventListener ??= () => {};
globalThis.removeEventListener ??= () => {};
globalThis.Element ??= globalThis.Node;

const { createDeckPane } = await import('../../../web/js/viewer/viewer-deck-pane.js');

test('viewer deck pane renders markdown in advice, section text, and remarks, and strips markdown in titles', () => {
  const { restore } = installDom();
  globalThis.document.createDocumentFragment = () => dom.makeEl('#fragment');
  try {
    const icon = () => dom.makeEl('span');
    const paneButton = dom.makeEl('button');
    const root = dom.makeEl('div');
    const blocks = [
      { id: 1, type: 'section', archived: false, heading: '## **Section** title', description: '**Context** with `code`' },
      { id: 2, type: 'attachment', archived: false, caption: '**Caption**', panel: 3 },
      { id: 3, type: 'text', archived: false, content: '## **Which** option?\nPrefer **A** with `flag`',
        choices: [{ key: 'a', label: 'A' }] },
    ];
    const remarks = [
      { id: 9, block: 2, author: 'louis', body: 'Fix **padding** and `gap`', created_at: '2026-01-01T10:00:00Z' },
    ];
    const pane = createDeckPane({
      tid: 1,
      getItem: () => ({ id: 2, bloc: 2, titre: '**Slide** title', name: 'slide.png' }),
      paneButton,
      getRoot: () => root,
      measure() {},
      updateStrip() {},
      icons: { prec: icon, suiv: icon },
      A: {
        canWrite: true,
        choix: () => [{ cle: 'a', libelle: 'A' }],
        lire: () => ({ status: null, remarks: [] }),
        libelleRemarques: () => '',
        contexte: () => ({ blocks, remarks }),
        note: () => null,
        decider: async () => {},
        remarquer: async () => {},
      },
    });
    pane.maj();

    const q = pane.el.querySelector('.video-q');
    assert.ok(!q.textContent.includes('##') && !q.textContent.includes('**'), `question kept raw markdown: ${q.textContent}`);
    assert.match(q.textContent, /Which option\?/);

    const adv = pane.el.querySelector('.video-q-adv');
    assert.ok(adv.querySelector('strong')?.textContent === 'A');
    assert.ok(adv.querySelector('code')?.textContent === 'flag');

    const secTitle = pane.el.querySelector('.video-vo-st');
    assert.ok(!secTitle.textContent.includes('##') && !secTitle.textContent.includes('**'));
    const secBody = pane.el.querySelector('.video-vo-sx');
    assert.equal(secBody.querySelector('strong')?.textContent, 'Context');
    assert.equal(secBody.querySelector('code')?.textContent, 'code');

    const rem = pane.el.querySelector('.video-vo-rt');
    assert.equal(rem.querySelector('strong')?.textContent, 'padding');
    assert.equal(rem.querySelector('code')?.textContent, 'gap');
  } finally {
    restore();
  }
});
