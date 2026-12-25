// The "facts" line of the open card (network-pure.js) and the behavioral wiring of
// session cards and tooltips (network-tags.js, network-tips.js).
import assert from 'node:assert/strict';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import { installFakeDom } from './network-test-helpers.mjs';

const STATIC = fileURLToPath(new URL('../../../web/', import.meta.url));
const I = await import(STATIC + 'js/i18n/i18n-pure.js');
const R = await import(STATIC + 'js/network/network-pure.js');

test('facts: messages, recent, threads and gesture', () => {
  I.setAppLanguage('fr');
  const s = { messages: 12, recent: 4, threads: [1, 2], state: 'vivante' };
  assert.equal(R.sessionFactsText(s, '3 h', 10),
    '12 messages sur 3 h (4 en 10 min) · 2 fils · double-clic : un fil avec cette session');
});

test('facts: singular, no recent; ended without gesture', () => {
  I.setAppLanguage('fr');
  assert.equal(R.sessionFactsText({ messages: 1, threads: [1], state: 'ended' }, '24 h', 10),
    '1 message sur 24 h · 1 fil');
});

test('session card carries details, mouse tooltip stays silent, and hovered card opens before measurement', async () => {
  const env = installFakeDom();
  try {
    env.mountNetworkDom();
    const { sessionTag, resolveTags } = await import(STATIC + 'js/network/network-tags.js');
    const { showTipNode } = await import(STATIC + 'js/network/network-tips.js');
    const { graph } = await import(STATIC + 'js/network/network-graph.js');
    I.setAppLanguage('en');

    // Prevent background history fetches during sessionTag
    graph.curvesRead = { readAt: Date.now(), inFlight: false };
    graph.dayCurvesRead = { readAt: Date.now(), inFlight: false };

    const session = {
      session_id: 7,
      code: 'abc',
      role: 'Planner',
      agent_handle: 'odea-claude@host',
      agent_type: 'claude-code',
      state: 'listening',
      messages: 5,
      recent: 1,
      threads: [1],
    };
    const cardEl = env.doc.createElement('div');
    sessionTag(cardEl, session);
    const more = cardEl.querySelector('.gl-more');
    assert.ok(more, 'session card contains .gl-more details block');
    assert.ok(more.querySelector('.tt-facts'), '.gl-more holds session facts');

    const tip = env.doc.querySelector('#gtip');
    tip.hidden = false;
    showTipNode({ id: 's:abc', sess: session }, false);
    assert.equal(tip.hidden, true, 'mouse hover on individual session hides the tooltip');

    showTipNode({ id: 's:abc', sess: session }, true);
    assert.equal(tip.hidden, false, 'touch tap on individual session opens the tooltip');
    assert.ok(tip.querySelector('.tt-facts'), 'touch tooltip renders session details');

    // Verify resolveTags toggles 'hovered' BEFORE measuring offsetWidth/offsetHeight.
    let hoveredWhenMeasured = false;
    Object.defineProperty(cardEl, 'offsetWidth', {
      configurable: true,
      get() {
        hoveredWhenMeasured = cardEl.classList.contains('hovered');
        return hoveredWhenMeasured ? 240 : 120;
      },
    });
    const pending = [{ el: cardEl, key: 's:abc', x: 200, y: 200, dCam: 10, hum: false, armed: false }];
    resolveTags(pending, 800, 500, 's:abc');
    assert.equal(hoveredWhenMeasured, true, 'card opens (hovered class) before offsetWidth is measured');
    assert.equal(cardEl.__w, 240);
  } finally {
    env.restore();
  }
});
