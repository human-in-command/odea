// Threads: the handoff line, same tool then another tool, and the thread of a sleeping session.
export default async function ({ page, seed, step, shot, open, note }) {
  const data = seed.sessions || {};
  for (const key of ['same', 'other', 'asleep']) {
    await step(`thread-${key}`, async () => {
      await open(`/threads/${data[key].thread}`);
      const main = page.locator('#thread-main');
      await main.locator('.cmp-text').waitFor();
      await shot(`thread-${key}`);
      // Events of a handoff are folded together: open every fold before reading.
      for (const fold of await main.locator('details:not([open]) > summary, button[aria-expanded="false"]:not(.cmp-emoji-btn)').all()) {
        if (await fold.isVisible()) await fold.click({ timeout: 2000 }).catch(() => {});
      }
      await page.keyboard.press('Escape');
      await shot(`thread-${key}-unfolded`);
      note(`thread ${key} (${data[key].before_code || data[key].code} -> ${data[key].code}): ${(await main.innerText()).slice(0, 3000)}`);
    });
  }
}
