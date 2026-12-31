// Sessions: the board, a sleeping session, a handoff, the filters, opening and closing a row.
export default async function ({ page, seed, step, shot, open, note }) {
  const data = seed.sessions || {};
  const view = page.locator('#view-sessions');
  const chipOf = (entry) => view.locator(`.sb-chip[data-id="${entry.sid}"] .sb-name`);
  const closeDetail = async () => {
    await view.locator('.sb-close').click();
    await view.locator('.sb-detail').waitFor({ state: 'hidden' });
  };

  await step('board', async () => {
    await open('/sessions');
    await view.locator('.sb-table').waitFor();
    await shot('board');
    note(`board: ${(await view.locator('.sb-page').innerText()).slice(0, 2500)}`);
  });
  await step('by-machine', async () => {
    await view.locator('.sb-tools button').nth(1).click();
    await shot('by-machine');
    await view.locator('.sb-tools button').nth(0).click();
  });
  await step('search', async () => {
    await view.locator('.sb-search').fill('Writer');
    await shot('search');
    await view.locator('.sb-search').fill('zzz');
    await shot('search-empty');
    await view.locator('.sb-search').press('Escape');
  });
  await step('state-filters', async () => {
    const chips = view.locator('.sb-states .fb-chip');
    const total = await chips.count();
    for (let i = 1; i < total; i += 1) {
      await chips.nth(i).click();
      await shot(`state-${i}`);
    }
    await chips.first().click();
  });
  for (const key of ['asleep', 'same', 'other']) {
    await step(`row-${key}`, async () => {
      await chipOf(data[key]).click();
      const detail = view.locator('.sb-detail');
      await detail.waitFor();
      await shot(`row-${key}`);
      note(`detail ${key}: ${await detail.innerText()}`);
      await closeDetail();
      await shot(`row-${key}-closed`);
    });
  }
  await step('actions', async () => {
    await chipOf(data.same).click();
    const actions = view.locator('.sb-detail .sb-actions button');
    await actions.first().waitFor();
    const labels = await actions.allInnerTexts();
    note(`actions: ${labels.join(' / ')}`);
    for (let i = 0; i < labels.length; i += 1) {
      if (!await actions.nth(i).isEnabled()) continue;
      // The first gesture leaves for the thread; the others open a strip or a form.
      if (i === 0) continue;
      await step(`action-${i}`, async () => {
        await actions.nth(i).click();
        await page.waitForTimeout(600);
        await shot(`action-${i}`);
        const strip = view.locator('.sb-strip .gs-strip');
        if (await strip.count()) {
          await strip.locator('.gs-strip-act button, button').filter({ hasText: /Annuler|Cancel|Fermer|Close/ }).first().click();
        }
        await page.keyboard.press('Escape');
        await chipOf(data.same).click();
        await actions.first().waitFor();
      });
    }
    await closeDetail();
  });
  await step('select', async () => {
    await view.locator('.sb-chip .sb-mark input, .sb-chip .sb-mark button').first().click();
    await shot('selection');
    await page.keyboard.press('Escape');
    await open('/sessions');
  });
  await step('ended', async () => {
    await view.locator('.sb-ended').click();
    await view.locator('.ss-list').waitFor();
    await shot('ended');
    note(`ended: ${(await view.locator('.ss-list').innerText()).slice(0, 1500)}`);
    await view.locator('.ss-l.terminee .ss-c-menu button').first().click();
    await shot('ended-menu');
    await page.keyboard.press('Escape');
  });
  await step('deep-link', async () => {
    await open(`/sessions#s${data.asleep.sid}`);
    await shot('deep-link-asleep');
  });
}
