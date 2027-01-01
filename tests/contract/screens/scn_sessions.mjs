export default async function ({ page, seed, step, shot, open, note, variant }) {
  const data = seed.sessions || {};
  const view = page.locator('#view-sessions');
  const chipOf = (entry) => view.locator(`.sb-chip[data-id="${entry.sid}"] .sb-name`);
  const sideways = async (when) => {
    const found = await page.evaluate(() => {
      const scrolled = [document.scrollingElement, ...document.querySelectorAll('body *')]
        .filter((el) => el.scrollLeft > 0).map((el) => `${el.tagName}.${el.className}=${el.scrollLeft}`);
      const wide = [...document.querySelectorAll('#view-sessions *')]
        .filter((el) => el.getBoundingClientRect().right > innerWidth + 1 && !el.closest('.fb-seg'))
        .slice(0, 5).map((el) => `${el.tagName}.${el.className}:${Math.round(el.getBoundingClientRect().right)}`);
      return { scrolled, wide, page: document.documentElement.scrollWidth, window: innerWidth };
    });
    note(`sideways ${when}: ${JSON.stringify(found)}`);
  };
  const openRow = async (entry) => {
    if (!await view.locator('.sb-detail').isVisible()) await chipOf(entry).click();
    await view.locator('.sb-detail .sb-actions button').first().waitFor();
  };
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
  if (variant.size === 'phone') await step('state-filters', async () => {
    const chips = view.locator('.sb-states .fb-chip');
    const total = await chips.count();
    for (let i = 1; i < total; i += 1) {
      await chips.nth(i).click();
      await shot(`state-${i}`);
    }
    await chips.last().click();
    await shot('state-last-after');
    await sideways('after state filters');
    await chips.first().click();
  });
  for (const key of ['asleep', 'same', 'other']) {
    await step(`row-${key}`, async () => {
      await sideways(`before row-${key}`);
      await chipOf(data[key]).click();
      const detail = view.locator('.sb-detail');
      await detail.waitFor();
      await shot(`row-${key}`);
      note(`detail ${key}: ${await detail.innerText()}`);
      await closeDetail();
      await shot(`row-${key}-closed`);
      await sideways(`after row-${key}`);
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
      if (i === 0) continue;
      await step(`action-${i}`, async () => {
        await actions.nth(i).click();
        await page.waitForTimeout(600);
        await shot(`action-${i}`);
        const strip = view.locator('.sb-strip .gs-strip');
        if (await strip.count()) {
          const close = strip.locator('.gs-strip-act button.btn').filter({ hasText: /Annuler|Cancel|Fermer|Close/ }).first();
          const covering = await close.evaluate((button) => {
            button.scrollIntoView({ block: 'nearest' });
            const box = button.getBoundingClientRect();
            const top = document.elementFromPoint(box.x + box.width / 2, box.y + box.height / 2);
            return top === button || button.contains(top) ? '' : `${top?.tagName}.${top?.className}`;
          });
          if (covering) {
            await shot(`action-${i}-close-covered`);
            await open('/sessions');
            throw new Error(`the close button is covered by ${covering}`);
          }
          await shot(`action-${i}-close-reachable`);
          await close.click();
        }
        await page.keyboard.press('Escape');
        await openRow(data.same);
      });
      await openRow(data.same).catch(() => {});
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
