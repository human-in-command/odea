export async function show(page, open, view) {
  await open('/');
  const tab = page.locator(`nav.nav .tab[data-view="${view}"]`);
  if (await tab.isVisible()) {
    await tab.click();
  } else {
    await page.click('#plus-btn');
    await page.click(`#plus-pop [data-view="${view}"]`);
  }
  await page.locator(`#view-${view}`).waitFor();
}
