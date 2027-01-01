import assert from 'node:assert/strict';
import { call, collect } from './calls.mjs';
import { show } from './nav.mjs';

export default async function ({ page, seed, step, shot, open, note }) {
  const { headers, thread } = seed.subscriptions;
  const owner = seed.base.owner;
  const account = async (label) => {
    const panel = await call('GET', '/api/v3/ui/quotas', null, owner);
    const found = collect(panel, (node) => node.mode && node.id && JSON.stringify(node).includes(label));
    assert.ok(found.length, `no subscription ${label} in the panel`);
    return found.at(-1);
  };
  const setMode = async (label, mode) => call('POST',
    `/api/v3/ui/tool-accounts/${(await account(label)).id}/mode`, { mode }, owner);
  const propose = async (label, why) => call('POST',
    `/api/v3/tool-accounts/${(await account(label)).id}/setting-requests`,
    { setting: 'mode', value: 'suspended', why, thread_id: thread }, headers);
  const card = (label) => page.locator('#view-pourtoi .pt-card.pt-fr-sys', { hasText: label });
  const reveal = async (label) => {
    await open('/');
    await page.locator('#view-pourtoi .pt-card').first().waitFor();
    const top = card(label).first();
    const peek = page.locator('#view-pourtoi .p2-peek-pending', { hasText: label }).first();
    await top.or(peek).first().waitFor();
    await page.waitForTimeout(1500);
    if (await top.count()) return;
    note(`the card of ${label} is not the top one of For you`);
    await peek.click({ timeout: 5000 }).catch(async (error) => {
      const over = await peek.evaluate((node) => {
        const box = node.getBoundingClientRect();
        const hit = document.elementFromPoint(box.x + box.width / 2, box.y + box.height / 2);
        return `${JSON.stringify(box)} covered by ${hit ? `${hit.tagName}.${hit.className}` : 'nothing'}`;
      });
      note(`side card of ${label} refuses the click: ${over} :: ${error.message.slice(-600)}`);
      await peek.dispatchEvent('click');
    });
    await card(label).waitFor();
  };
  const refuseLeftovers = async () => {
    const pending = await call('GET', '/api/v3/ui/for-you', null, owner);
    for (const { id } of collect(pending, (node) => node.setting && node.state === 'pending' && node.id)) {
      await call('POST', `/api/v3/ui/subscription-requests/${id}/refuse`, {}, owner);
    }
  };
  const choose = async (label, index) => {
    await card(label).locator('.pt-copt').nth(index).click();
    await card(label).locator('.btn.primary').click();
  };

  await step('reset the three subscriptions', async () => {
    await refuseLeftovers();
    for (const label of ['Essai Team', 'Essai Solo', 'Essai Spare']) await setMode(label, 'manual');
  });

  await step('a proposal changes nothing before the answer', async () => {
    await propose('Essai Team', 'Keep this one for reviews.');
    await reveal('Essai Team');
    assert.equal((await account('Essai Team')).mode, 'manual');
    await shot('setting-card');
  });

  await step('accepting applies it and the screen says so', async () => {
    await choose('Essai Team', 0);
    await card('Essai Team').waitFor({ state: 'detached', timeout: 20000 });
    assert.equal((await account('Essai Team')).mode, 'suspended');
    await show(page, open, 'abonnements');
    const sheet = page.locator('#view-abonnements .sp-card', { hasText: 'Essai Team' }).first();
    await page.locator('#view-abonnements details.sp-inactive-fold:not([open]) > summary').click();
    await sheet.waitFor();
    await sheet.scrollIntoViewIfNeeded();
    note(`changed sheet: ${await sheet.getAttribute('class')} :: ${(await sheet.innerText()).slice(0, 400)}`);
    await shot('after-accept');
  });

  await step('refusing leaves the setting as it was', async () => {
    await propose('Essai Solo', 'Nearly used up.');
    await reveal('Essai Solo');
    await choose('Essai Solo', 1);
    await card('Essai Solo').waitFor({ state: 'detached', timeout: 20000 });
    assert.equal((await account('Essai Solo')).mode, 'manual');
    await shot('after-refuse');
  });

  await step('a setting changed meanwhile is not overwritten', async () => {
    await propose('Essai Spare', 'Spare it.');
    await reveal('Essai Spare');
    await setMode('Essai Spare', 'auto');
    await choose('Essai Spare', 0);
    await page.waitForTimeout(3000);
    await shot('changed-meanwhile');
    note(`changed meanwhile, screen says: ${(await page.locator('#view-pourtoi').innerText()).slice(0, 600)}`);
    assert.equal((await account('Essai Spare')).mode, 'auto');
    await open('/');
    await page.waitForTimeout(3000);
    await shot('changed-meanwhile-reloaded');
    note(`offered again after a reload: ${await card('Essai Spare').count()}`);
  });
}
