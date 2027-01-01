import assert from 'node:assert/strict';
import { call } from './calls.mjs';
import { show } from './nav.mjs';

export default async function ({ page, seed, step, shot, open, note, variant }) {
  const long = variant.name === 'desktop-dark-fr';
  const redraws = [];
  if (long) await page.emulateMedia({ reducedMotion: 'no-preference' });
  page.on('request', (request) => {
    if (request.method() !== 'POST' || !request.url().endsWith('/api/v3/ui/telemetry')) return;
    for (const event of request.postDataJSON()?.events || []) {
      if (event.kind !== 'network_redraw') continue;
      const read = (key) => Number(new RegExp(`${key}=([0-9.]+)`).exec(event.detail || '')?.[1] || 0);
      redraws.push({ step: event.step, moved: read('moved'), placed: read('placed'), travel: read('max_travel'), detail: event.detail });
    }
  });
  const flush = () => page.waitForTimeout(12000);
  const places = () => page.evaluate(() => [...document.querySelectorAll('#view-reseau *')]
    .filter((node) => !node.children.length && node.textContent.trim().length > 3 && node.offsetParent
      && !node.textContent.trim().startsWith('\u25c7'))
    .map((node) => {
      const box = node.getBoundingClientRect();
      return [node.textContent.trim(), Math.round(box.x), Math.round(box.y)];
    }));
  const shifted = (from, to) => from.map(([name, x, y]) => {
    const near = to.filter(([other]) => other === name).map(([, ox, oy]) => Math.hypot(ox - x, oy - y));
    return [name, near.length ? Math.round(Math.min(...near)) : 'gone'];
  }).filter(([, distance]) => distance === 'gone' || distance > 4);

  const outside = () => page.evaluate(async () => {
    const { graph } = await import('/static/js/network/network-graph.ts');
    const round = (value) => Math.round(value);
    const islands = new Map((graph.g5?.islands || []).map((island) => [island.repo, island]));
    return [...graph.nodes.values()].filter((node) => node.sess).flatMap((node) => {
      const repo = graph.g5.sessions.get(node.id) && [...islands.keys()]
        .find((name) => name.endsWith(node.sess.repo || ''));
      const island = islands.get(repo);
      if (!island) return [];
      const far = Math.hypot(node.x - island.x, node.z - island.z) - island.R;
      if (far <= 1) return [];
      return [{ id: node.id, repo, far: round(far), R: round(island.R), at: [round(node.x), round(node.z)],
        centre: [round(island.x), round(island.z)], aim: node.__g5 && [round(node.__g5.x), round(node.__g5.z)] }];
    });
  });

  await step('the view opens with its towers', async () => {
    await show(page, open, 'reseau');
    await page.locator('#view-reseau canvas').first().waitFor({ timeout: 20000 });
    await page.waitForTimeout(3000);
    await shot('open');
  });

  if (long) {
    await step('a new session is placed without moving the others', async () => {
      await flush();
      const mark = redraws.length;
      const towers = () => page.locator('#view-reseau .fb-chip, #view-reseau button', { hasText: /^(Tout|All)/ })
        .first().innerText();
      const before = await towers();
      const placesBefore = await places();
      await shot('before-arrival');
      note(`towers outside their project circle before: ${JSON.stringify(await outside())}`);
      const token = { 'X-Odea-Token': seed.base.token };
      const newcomer = await call('POST', '/api/v3/sessions', {
        agent_type: 'codex', adapter: 'codex', name: 'demo-newcomer', repo: 'demo-shop', role: 'Newcomer',
        session_key: 'bench-demo-newcomer',
      }, token);
      await call('POST', '/api/v3/threads', { subject: 'Welcome aboard', goal: 'Meet the newcomer',
        participants: ['admin@odea'] }, { ...token, 'X-Odea-Session': String(newcomer.session_id) });
      await flush();
      note(`towers: ${before} then ${await towers()}`);
      assert.notEqual(await towers(), before, 'the new session does not show without a reload');
      note(`labels moved by the arrival, in pixels: ${JSON.stringify(shifted(placesBefore, await places()))}`);
      note(`arrival: ${JSON.stringify(redraws.slice(mark))}`);
      await shot('arrival');
    });

    await step('the quiet tidying never sends a tower far', async () => {
      const settled = await places();
      const linked = seed.network.sessions;
      for (const [first, second] of [[2, 3], [2, 6], [0, 5], [4, 8]]) {
        await call('POST', '/api/v3/threads', { subject: `Across ${first}-${second}`, goal: 'Pull two projects together',
          participants: [linked[second][1]] }, linked[first][0]);
      }
      await page.waitForTimeout(60000);
      note(`labels moved while quiet, in pixels: ${JSON.stringify(shifted(settled, await places()))}`);
      note(`all redraws: ${JSON.stringify(redraws)}`);
      await shot('tidied');
      const strays = await outside();
      note(`towers outside their project circle after tidying: ${JSON.stringify(strays)}`);
      assert.equal(strays.length, 0, 'a tower stands outside its project circle');
      assert.ok(redraws.every((event) => event.travel <= 120), 'a tower travelled more than 120 units');
    });
  }

  await step('reframing keeps the view whole', async () => {
    await page.locator('#view-reseau button.gtool', { hasText: /Recadrer|Reframe/ }).first().click();
    await page.waitForTimeout(1500);
    await shot('reframed');
  });
}
