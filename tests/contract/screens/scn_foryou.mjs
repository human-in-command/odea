import assert from 'node:assert/strict';
import { call, collect } from './calls.mjs';

const TOP = '#view-pourtoi .pt-card.above';
const RIBBON = '#view-pourtoi .pt-fr-ribbon';

export default async function ({ page, seed, step, shot, open, note, variant }) {
  const data = seed.foryou;
  const owner = seed.base.owner;
  const questions = {
    normal: `Which changelog tone should we keep? (${variant.name})`,
    background: `Should the old fixtures be archived someday? (${variant.name})`,
    blocking: `The migration is stuck: which branch do we keep? (${variant.name})`,
    timed: `Short window: publish the hotfix tonight? (${variant.name})`,
    urgent: `Short window: roll back the last build? (${variant.name})`,
  };
  const threads = new Set();
  const ask = async (role, timing = {}) => {
    const { headers } = data[role];
    const thread = await call('POST', '/api/v3/threads', {
      subject: `Demo ${role} (${variant.name})`, goal: 'Try For you', participants: ['admin@odea'],
    }, headers);
    threads.add(thread.id);
    await call('POST', `/api/v3/threads/${thread.id}/messages`, { content: questions[role], request: {
      recipients: ['admin@odea'], question: true, confirm: true, options: [{ label: 'Yes' }, { label: 'No' }],
      ...timing } }, headers);
  };
  const topShows = (text, timeout = 20000) => page.waitForFunction(([selector, wanted]) =>
    document.querySelector(selector)?.textContent.includes(wanted), [TOP, text], { timeout });
  const onTop = async (text) => topShows(text).catch(async (error) => {
    note(`top card instead: ${(await page.locator(TOP).first().innerText().catch(() => 'none')).slice(0, 300)}`);
    throw error;
  });
  const level = (name) => page.locator(`${RIBBON} .level-${name}`);

  await step('the blocking question opens first and the ribbon shows the levels', async () => {
    await ask('normal');
    await ask('background', { urgency: 'background' });
    await ask('blocking', { urgency: 'blocking' });
    await open('/');
    await onTop(questions.blocking);
    note(`ribbon: ${await page.locator(RIBBON).innerText()}`);
    await shot('levels');
  });

  await step('a timed question arriving keeps the open card and takes the top on return', async () => {
    await ask('timed', { expires_in: '30m' });
    await level('timed').waitFor();
    await page.waitForTimeout(2000);
    await shot('timed-arrived');
    await onTop(questions.blocking);
    await open('/');
    await onTop(questions.timed);
    const before = await page.textContent(`${TOP} .pt-count`);
    await page.waitForTimeout(2500);
    assert.notEqual(await page.textContent(`${TOP} .pt-count`), before);
    assert.equal(await page.locator(`${TOP} .pt-g.rappel`).count(), 0);
    await shot('timed');
  });

  await step('answering it moves to the blocking question', async () => {
    await page.locator(`${TOP} .pt-copt`).first().click();
    await page.locator(`${TOP} .pt-reply .btn.primary`).click();
    await onTop(questions.blocking);
    await shot('answered');
  });

  await step('the ribbon filters one level and a second press restores the queue', async () => {
    await level('background').click();
    await page.waitForFunction((selector) =>
      document.querySelector(selector)?.textContent.includes('old fixtures'), TOP);
    await shot('filtered');
    await level('background').click();
    assert.equal(await level('background').getAttribute('aria-pressed'), 'false');
    await onTop(questions.blocking);
  });

  if (variant.name === 'desktop-dark-fr') {
    await step('a text typed on a card survives a newer urgent card', async () => {
      const free = page.locator(`${TOP} .pt-text`).first();
      await free.fill('draft kept');
      await ask('urgent', { expires_in: '2m' });
      await page.waitForTimeout(4000);
      await shot('arrival-while-typing');
      note(`after arrival, top card: ${(await page.textContent(TOP)).slice(0, 200)}`);
      assert.equal(await free.inputValue(), 'draft kept');
      await free.fill('');
    });

    await step('an unanswered timed question expires and leaves the pile', async () => {
      const deadline = Date.now() + 170000;
      let expired = [];
      while (!expired.length && Date.now() < deadline) {
        await page.waitForTimeout(5000);
        const history = await call('GET', '/api/v3/ui/for-you/history', null, owner);
        expired = collect(history, (node) => node.expired_at && JSON.stringify(node).includes(questions.urgent));
      }
      assert.ok(expired.length, 'no expired question in the history');
      await page.waitForTimeout(3000);
      await shot('expired');
      const pending = await page.locator('#view-pourtoi .pt-card.above, #view-pourtoi .p2-peek-pending')
        .allInnerTexts();
      assert.ok(!pending.join(' ').includes('roll back the last build'), 'the expired question still waits');
    });
  }

  await step('clear the questions of this variant', async () => {
    const pending = await call('GET', '/api/v3/ui/for-you', null, owner);
    const ids = new Set(collect(pending, (node) => node.request_id && threads.has(node.thread_id))
      .map((node) => node.request_id));
    for (const id of ids) {
      await call('POST', '/api/v3/ui/answer', { request_id: id, options: [0] }, owner)
        .catch((error) => note(`not cleared: ${error.message}`));
    }
  });
}
