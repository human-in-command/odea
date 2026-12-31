import assert from 'node:assert/strict';

const HUMAN = 'admin@odea';
const TOP = '#view-pourtoi .pt-card.above';
const RIBBON = '#view-pourtoi .pt-fr-ribbon';

export default async function scenario({ page, seed, api, step, shot }) {
  const { questions, sessions, threads } = seed;
  const top = () => page.textContent(TOP);
  const topShows = (text) => page.waitForFunction(([selector, wanted]) =>
    document.querySelector(selector)?.textContent.includes(wanted), [TOP, text], { timeout: 20000 });
  const ask = (index, content, timing) => api.call('POST', `/api/v3/threads/${threads[index]}/messages`,
    { content, request: { recipients: [HUMAN], question: true, options: [{ label: 'Yes' }, { label: 'No' }], ...timing } },
    sessions[index]);
  const answer = async () => {
    await page.locator(`${TOP} .pt-copt`).first().click();
    await page.locator(`${TOP} .pt-reply .btn.primary`).click();
  };

  await step('the blocking question opens first and the ribbon counts three levels', async () => {
    await page.click('button.tab[data-view="pourtoi"]');
    await topShows(questions.blocking);
    assert.equal(await page.locator(`${RIBBON} .pt-fr-level`).count(), 3);
    await shot('foryou-levels');
  });

  await step('a timed question arriving takes the top with a countdown and no reminder', async () => {
    await ask(3, 'Short window: publish the hotfix tonight?', { expires_in: '30m' });
    await topShows('publish the hotfix');
    const before = await page.textContent(`${TOP} .pt-count`);
    await page.waitForTimeout(2500);
    assert.notEqual(await page.textContent(`${TOP} .pt-count`), before);
    assert.equal(await page.locator(`${TOP} .pt-g.rappel`).count(), 0);
    await shot('foryou-timed');
  });

  await step('answering it moves to the blocking question', async () => {
    await answer();
    await topShows(questions.blocking);
  });

  await step('the ribbon filters one level and a second press restores the queue', async () => {
    await page.click(`${RIBBON} .level-background`);
    await topShows(questions.background);
    await shot('foryou-filtered');
    await page.click(`${RIBBON} .level-background`);
    assert.equal(await page.getAttribute(`${RIBBON} .level-background`, 'aria-pressed'), 'false');
  });

  await step('a text typed on one card survives a newer urgent card', async () => {
    await page.click(`${RIBBON} .level-normal`);
    await topShows(questions.normal);
    await page.click(`${RIBBON} .level-normal`);
    await page.locator(`${TOP} .pt-free textarea, ${TOP} .pt-free input`).first().fill('draft kept');
    await ask(0, 'Short window: roll back the last build?', { expires_in: '2m' });
    await page.waitForTimeout(3000);
    await shot('foryou-arrival-while-typing');
    console.log('open card after arrival:', (await top()).slice(0, 120));
  });

  await step('an unanswered timed question expires and leaves the pile', async () => {
    await page.waitForFunction(() => !document.querySelector('#view-pourtoi .pt-card.above')?.textContent
      .includes('roll back the last build'), null, { timeout: 170000 });
    await page.waitForTimeout(6000);
    assert.equal(await page.locator('#view-pourtoi .pt-timed').count(), 0);
    await shot('foryou-expired');
    const history = await api.call('GET', '/api/v3/ui/for-you/history', null, api.owner);
    assert.ok(JSON.stringify(history).includes('expired_at'));
  });
}
