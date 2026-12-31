export default async function ({ page, seed, step, shot, open, note, api, variant }) {
  const data = seed.sessions || {};
  if (variant.name === 'desktop-dark-fr') await step('served-lines', async () => {
    for (const key of ['same', 'other', 'asleep']) {
      const thread = await api('GET', `/api/v3/threads/${data[key].thread}`);
      const messages = await api('GET', `/api/v3/threads/${data[key].thread}/messages?limit=50&after=0`);
      const lines = (messages.body?.items || []).map((m) => ({ id: m.id, kind: m.kind, event: m.event,
        stage: m.event_data?.handoff?.stage, content: String(m.content || '').slice(0, 160) }));
      note(`served ${key}: last_message_id=${thread.body?.last_message_id} ${JSON.stringify(lines)}`);
    }
  });
  for (const key of ['same', 'other', 'asleep']) {
    await step(`thread-${key}`, async () => {
      await open(`/threads/${data[key].thread}`);
      const main = page.locator('#thread-main');
      await main.locator('.cmp-text').waitFor();
      await shot(`thread-${key}`);
      for (const fold of await main.locator('details:not([open]) > summary, button[aria-expanded="false"]:not(.cmp-emoji-btn)').all()) {
        if (await fold.isVisible()) await fold.click({ timeout: 2000 }).catch(() => {});
      }
      await page.keyboard.press('Escape');
      await shot(`thread-${key}-unfolded`);
      note(`thread ${key} (${data[key].before_code || data[key].code} -> ${data[key].code}): ${(await main.innerText()).slice(0, 3000)}`);
    });
  }
  if (variant.name === 'phone-light-en') await step('after-a-message', async () => {
    for (const key of ['same', 'other']) {
      await open(`/threads/${data[key].thread}`);
      const main = page.locator('#thread-main');
      await main.locator('.composer .cmp-text').fill('A message written after the handoff.');
      await main.locator('.composer .cmp-send').click();
      await page.waitForTimeout(1500);
      await open(`/threads/${data[key].thread}`);
      await main.getByText('A message written after the handoff.').first().waitFor();
      await shot(`thread-${key}-after-a-message`);
      note(`after a message ${key}: ${(await main.innerText()).slice(0, 1500)}`);
    }
  });
}
