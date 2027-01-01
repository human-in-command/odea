import assert from 'node:assert/strict';
import { call, collect } from './calls.mjs';

const TOP = '#view-pourtoi .p2-carousel-stage .pt-fr-sys';

export default async function ({ page, seed, step, shot, open, note, variant }) {
  const data = seed.requests;
  const owner = seed.base.owner;

  const read = () => call('GET', '/api/v3/ui/for-you', null, owner);

  const bring = async (marker) => {
    await open('/');
    for (let turn = 0; turn < 12; turn += 1) {
      const text = await page.locator(TOP).first().innerText({ timeout: 1000 }).catch(() => '');
      if (text.includes(marker)) return;
      await page.evaluate(() => document.activeElement?.blur());
      await page.keyboard.press('ArrowRight');
      await page.waitForTimeout(400);
    }
    note(`never reached "${marker}", top card: ${(await page.locator(TOP).first().innerText({ timeout: 1000 }).catch(() => 'none')).slice(0, 300)}`);
    assert.fail(`no card for ${marker}`);
  };

  const answer = async (index) => {
    await page.locator(`${TOP} .pt-copt`).nth(index).click();
    await page.locator(`${TOP} .pt-free .btn.primary`).click();
    await page.waitForTimeout(2500);
  };

  const secret = async (verb) => {
    const label = `Deploy key to ${verb} (${variant.name})`;
    const thread = await call('POST', '/api/v3/threads', {
      subject: `Vault ${verb} (${variant.name})`, goal: 'Try a blocked secret', participants: [data.handle],
    }, data.sender);
    await call('POST', `/api/v3/threads/${thread.id}/secrets`, {
      secret: `bench-value-${verb}-${variant.name}`, label, recipient_session_ids: [data.recipient_id],
    }, data.sender);
    const card = collect(await read(), (node) => node.label === label)[0];
    assert.ok(card, 'no secret approval in For you');
    const claim = () => call('GET', `/api/v3/threads/${thread.id}/secrets/${card.id}`, null, data.recipient)
      .then(() => 'given', (error) => error.message.slice(0, 200));
    return { label, claim };
  };

  for (const [verb, index] of [['accept', 0], ['refuse', 1]]) {
    await step(`a blocked secret is an ordinary card and can be told to ${verb}`, async () => {
      const { label, claim } = await secret(verb);
      note(`${verb}, before the answer: ${await claim()}`);
      await bring(label);
      await shot(`secret-${verb}-card`);
      await answer(index);
      await shot(`secret-${verb}-answered`);
      assert.equal(collect(await read(), (node) => node.label === label).length, 0, 'the card still waits');
      const after = await claim();
      note(`${verb}, after the answer: ${after}`);
      assert.equal(after === 'given', verb === 'accept');
    });
  }

  const ending = async (verb) => {
    const declare = async (role) => {
      const token = { 'X-Odea-Token': seed.base.token };
      const name = `demo-${role}-${verb}-${variant.name}`;
      const reply = await call('POST', '/api/v3/sessions', {
        agent_type: 'codex', adapter: 'codex', name, repo: 'demo-shop', role: 'Builder', session_key: name,
      }, token);
      return { id: reply.session_id, headers: { ...token, 'X-Odea-Session': String(reply.session_id) } };
    };
    const asker = await declare('asker');
    const target = await declare('target');
    const reason = `The work is over, ${verb} it (${variant.name})`;
    await call('POST', `/api/v3/sessions/${target.id}/termination-requests`, { reason }, asker.headers);
    return reason;
  };

  const ends = [['keep', 1]];
  if (variant.name === 'desktop-dark-fr' || variant.name === 'phone-light-en') ends.push(['end', 0]);
  for (const [verb, index] of ends) {
    await step(`a session end is an ordinary card and can be told to ${verb}`, async () => {
      const reason = await ending(verb);
      await bring(reason);
      await shot(`end-${verb}-card`);
      await answer(index);
      await shot(`end-${verb}-answered`);
      const left = collect(await read(), (node) => node.reason === reason);
      note(`${verb}, after the answer: ${JSON.stringify(left.map((card) => [card.state, card.connector_step]))}`);
      if (verb === 'keep') assert.equal(left.length, 0, 'the card still waits');
      else {
        assert.ok(!left.some((card) => card.state === 'pending'), 'the answer was not recorded');
        const answered = page.locator(TOP, { hasText: reason });
        const presses = [...Array(6).fill('ArrowRight'), ...Array(6).fill('ArrowLeft')];
        for (const press of presses) {
          if (await answered.count()) break;
          await page.evaluate(() => document.activeElement?.blur());
          await page.keyboard.press(press);
          await page.waitForTimeout(400);
        }
        await shot('end-still-shown');
        assert.ok(await answered.count(), 'the approved session end is not shown again without a reload');
      }
    });
  }
}
