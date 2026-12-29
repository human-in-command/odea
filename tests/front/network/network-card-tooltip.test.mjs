
import assert from 'node:assert/strict';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import { installFakeDom } from './network-test-helpers.mjs';

const STATIC = fileURLToPath(new URL('../../../web/', import.meta.url));
const I = await import(STATIC + 'js/i18n/i18n-pure.ts');
const R = await import(STATIC + 'js/network/network-pure.ts');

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
    const { sessionTag, resolveTags } = await import(STATIC + 'js/network/network-tags.ts');
    const { showTipNode } = await import(STATIC + 'js/network/network-tips.ts');
    const { graph } = await import(STATIC + 'js/network/network-graph.ts');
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

test('cumulative-only sessions show distinct indicator and tooltip on desktop card and mobile touch tooltip', async () => {
  const env = installFakeDom();
  try {
    env.mountNetworkDom();
    const { sessionTag } = await import(STATIC + 'js/network/network-tags.ts');
    const { showTipNode } = await import(STATIC + 'js/network/network-tips.ts');
    const { graph } = await import(STATIC + 'js/network/network-graph.ts');
    const { cumulativeContextLabel, cumulativeContextDetail } = await import(STATIC + 'js/network/network-texts-pure.ts');

    graph.curvesRead = { readAt: Date.now(), inFlight: false };
    graph.dayCurvesRead = { readAt: Date.now(), inFlight: false };

    I.setAppLanguage('en');
    assert.equal(cumulativeContextLabel({ context_used: 850_000, nature: 'cumulative' }), 'Σ 850 k · cumulative');
    assert.match(cumulativeContextDetail({ context_used: 850_000, nature: 'cumulative' }), /850 k/);
    I.setAppLanguage('fr');
    assert.equal(cumulativeContextLabel({ context_used: 1_200_000, nature: 'cumulative' }), 'Σ 1,2 M · cumul');
    assert.match(cumulativeContextDetail({ context_used: 1_200_000, nature: 'cumulative' }), /1,2 M/);
    I.setAppLanguage('en');

    const cumulativeSession = {
      session_id: 11,
      code: 'cum1',
      role: 'Builder',
      agent_handle: 'agent@host',
      state: 'listening',
      messages: 3,
      recent: 1,
      threads: [1],
      metrics: { context_used: 850_000, nature: 'cumulative', state: 'ok' },
    };
    const fillSession = {
      ...cumulativeSession,
      session_id: 12,
      code: 'fil1',
      metrics: { context_used: 100_000, context_max: 200_000, percent: 50, nature: 'fill', state: 'ok' },
    };
    const absentSession = {
      ...cumulativeSession,
      session_id: 13,
      code: 'abs1',
      metrics: null,
    };
    const hibernatedCumulative = {
      ...cumulativeSession,
      session_id: 14,
      code: 'hib1',
      hibernated: true,
      state: 'hibernated',
    };

    const cumulCard = env.doc.createElement('div');
    sessionTag(cumulCard, cumulativeSession);
    assert.equal(cumulCard.dataset.ctxNature, 'cumulative');
    assert.equal(cumulCard.querySelector('.gl-pct'), null);
    assert.equal(cumulCard.querySelector('.gl-gauge'), null);
    const badge = cumulCard.querySelector('.gl-cumul');
    assert.ok(badge, 'cumulative card shows header Σ indicator');
    assert.equal(badge.textContent, 'Σ');
    assert.match(badge.title, /Cumulative counter only/);
    const jg = cumulCard.querySelector('.gl-jg.cumul');
    assert.ok(jg, 'cumulative card shows cumulative reading in details row');
    assert.equal(jg.textContent, 'Σ 850 k · cumulative');
    assert.match(jg.title, /Cumulative counter only/);
    const cardCumulNote = cumulCard.querySelector('.gl-more .tt-cumul');
    assert.ok(cardCumulNote, 'desktop card details include cumulative explanation');
    assert.match(cardCumulNote.textContent, /850 k/);

    const tip = env.doc.querySelector('#gtip');
    showTipNode({ id: 's:cum1', sess: cumulativeSession }, true);
    assert.equal(tip.hidden, false);
    const mobileCumulNote = tip.querySelector('.tt-cumul');
    assert.ok(mobileCumulNote, 'mobile touch tooltip includes cumulative explanation');
    assert.match(mobileCumulNote.textContent, /850 k/);

    for (const [label, sess] of [['fill', fillSession], ['absent', absentSession], ['hibernated', hibernatedCumulative]]) {
      const card = env.doc.createElement('div');
      sessionTag(card, sess);
      assert.equal(card.dataset.ctxNature, undefined, `${label}: no cumulative data attribute`);
      assert.equal(card.querySelector('.gl-cumul'), null, `${label}: no cumulative badge`);
      assert.equal(card.querySelector('.gl-more .tt-cumul'), null, `${label}: no cumulative detail line`);
      showTipNode({ id: `s:${sess.code}`, sess }, true);
      assert.equal(tip.querySelector('.tt-cumul'), null, `${label}: no cumulative touch tooltip line`);
    }
  } finally {
    env.restore();
  }
});
