const PALETTES = ['editorial', 'sideral'];

export default async function scenario({ page, step, shot, open, variant }) {
  if (variant.lang !== 'fr') return;
  const card = (machine) => page.locator(`#view-postes article[data-machine="${machine}"]`);
  const show = async (route) => {
    await open(route);
    await page.locator('#view-postes .machines-page').waitFor();
  };

  for (const palette of PALETTES) {
    await step(`list-${palette}`, async () => {
      await open('/');
      await page.evaluate((value) => localStorage.setItem('odea.palette', value), palette);
      await show('/machines');
      await shot(`list-${palette}`);
    });
    await step(`right-${palette}`, async () => {
      await card('chantier').locator('button.mcard-right').first().click();
      await shot(`right-${palette}`);
      await card('chantier').locator('button.mcard-right').first().click();
    });
    await step(`click-project-${palette}`, async () => {
      const right = card('chantier').locator('button.mcard-right').first();
      await right.click();
      const project = card('chantier').locator('[role="switch"][data-key$="/catalogue"]');
      await project.click();
      await card('chantier').locator('[role="switch"][data-key$="/catalogue"][aria-checked="false"]').waitFor();
      await shot(`click-project-${palette}`);
      await project.click();
      await card('chantier').locator('[role="switch"][data-key$="/catalogue"][aria-checked="true"]').waitFor();
      await right.click();
    });
    await step(`opened-${palette}`, async () => {
      await card('chantier').locator('a.mcard-open').click();
      await page.locator('#view-postes .mcard-opened').waitFor();
      await shot(`opened-${palette}`);
    });
    await step(`click-tool-${palette}`, async () => {
      await page.locator('#view-postes .mcard-opened [role="switch"][data-key^="tool|"]').click();
      await page.locator('#view-postes .mcard-opened .mb-sure').waitFor();
      await shot(`click-tool-${palette}`);
      await page.locator('#view-postes .mcard-opened [data-key="ask|no"]').click();
    });
    await step(`new-machine-${palette}`, async () => {
      await show('/machines');
      await page.locator('#view-postes .mcard-enroll summary').click();
      await shot(`new-machine-${palette}`);
    });
  }
}
