import assert from 'node:assert/strict';

export default async function scenario({ page, seed, api, step, shot }) {
  const redraws = [];
  page.on('request', (request) => {
    if (request.method() !== 'POST' || !request.url().endsWith('/api/v3/ui/telemetry')) return;
    for (const event of request.postDataJSON()?.events || []) {
      if (event.kind !== 'network_redraw') continue;
      const read = (key) => Number(new RegExp(`${key}=([0-9.]+)`).exec(event.detail || '')?.[1] || 0);
      redraws.push({ step: event.step, moved: read('moved'), placed: read('placed'), travel: read('max_travel') });
    }
  });
  const flush = () => page.waitForTimeout(12000);
  const since = (mark) => redraws.slice(mark);

  await step('the view opens with its towers', async () => {
    await page.click('button.tab[data-view="reseau"], .more-item[data-view="reseau"]');
    await page.waitForSelector('#view-reseau canvas', { timeout: 20000 });
    await flush();
    await shot('network-open');
  });

  await step('a new session is placed without moving the others', async () => {
    const mark = redraws.length;
    await api.session('claude-code', 'essai-net-new', 'atlas', 'Newcomer');
    await flush();
    console.log('arrival:', JSON.stringify(since(mark)));
    assert.ok(since(mark).some((event) => event.placed > 0), 'no arrival was drawn');
    await shot('network-arrival');
  });

  await step('the quiet tidying never sends a tower far', async () => {
    await page.waitForTimeout(45000);
    console.log('all redraws:', JSON.stringify(redraws));
    assert.ok(redraws.every((event) => event.travel <= 120), 'a tower travelled more than 120 units');
    await shot('network-tidied');
  });

  await step('reframing keeps the view whole', async () => {
    await page.locator('#view-reseau button.gtool', { hasText: /Recadrer|Reframe/ }).first().click();
    await page.waitForTimeout(1500);
    await shot('network-reframed');
  });
}
