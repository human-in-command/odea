import assert from 'node:assert/strict';

export default async function scenario({ page, seed, api, step, shot }) {
  const { session, thread } = seed;
  const panel = () => api.call('GET', '/api/v3/ui/quotas', null, api.owner);
  const account = async (label) => {
    const found = [];
    const walk = (node) => {
      if (!node || typeof node !== 'object') return;
      if (node.mode && node.id && JSON.stringify(node).includes(label)) found.push(node);
      Object.values(node).forEach(walk);
    };
    walk(await panel());
    assert.ok(found.length, `no subscription ${label} in the panel`);
    return found.at(-1);
  };
  const propose = async (label, value, why) => api.call('POST',
    `/api/v3/tool-accounts/${(await account(label)).id}/setting-requests`,
    { setting: 'mode', value, why, thread_id: thread }, session);
  const card = (label) => page.locator('#view-pourtoi .pt-card.pt-fr-sys', { hasText: label });
  const choose = async (label, index) => {
    await card(label).locator('.pt-copt').nth(index).click();
    await card(label).locator('.btn.primary').click();
    await card(label).waitFor({ state: 'detached', timeout: 20000 });
  };

  await step('a proposal changes nothing before the answer', async () => {
    const before = (await account('Essai Team')).mode;
    await propose('Essai Team', 'suspended', 'Keep this one for reviews.');
    await page.click('button.tab[data-view="pourtoi"]');
    await card('Essai Team').waitFor({ timeout: 20000 });
    assert.equal((await account('Essai Team')).mode, before);
    await shot('setting-card');
  });

  await step('accepting applies it and the screen says so', async () => {
    await choose('Essai Team', 0);
    assert.equal((await account('Essai Team')).mode, 'suspended');
    await page.click('button.tab[data-view="abonnements"], .more-item[data-view="abonnements"]');
    await page.locator('#view-abonnements', { hasText: 'Essai Team' }).waitFor();
    await shot('subscriptions-after-accept');
  });

  await step('refusing leaves the setting as it was', async () => {
    const before = (await account('Essai Solo')).mode;
    await propose('Essai Solo', 'suspended', 'Nearly used up.');
    await page.click('button.tab[data-view="pourtoi"]');
    await card('Essai Solo').waitFor({ timeout: 20000 });
    await choose('Essai Solo', 1);
    assert.equal((await account('Essai Solo')).mode, before);
  });

  await step('a setting changed meanwhile is not overwritten', async () => {
    await propose('Essai Spare', 'suspended', 'Spare it.');
    const spare = await account('Essai Spare');
    await card('Essai Spare').waitFor({ timeout: 20000 });
    await api.call('POST', `/api/v3/ui/tool-accounts/${spare.id}/mode`,
      { mode: spare.mode === 'manual' ? 'auto' : 'manual' }, api.owner);
    const chosen = (await account('Essai Spare')).mode;
    await card('Essai Spare').locator('.pt-copt').first().click();
    await card('Essai Spare').locator('.btn.primary').click();
    await page.waitForTimeout(3000);
    assert.equal((await account('Essai Spare')).mode, chosen);
    await shot('setting-changed-meanwhile');
  });
}
