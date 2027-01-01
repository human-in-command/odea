export default async function scenario({ page, step, shot, open, variant }) {
  if (variant.lang !== 'fr') return;
  const item = (machine) => page.locator(`#view-postes .ml-item[data-machine="${machine}"]`);
  const tab = async (machine, name) => {
    await open('/machines');
    const row = item(machine);
    if (await row.locator('.ml-detail').count() === 0) await row.locator('.ml-row-trigger').click();
    await row.locator(`[data-key^="tab|"][data-key$="|${name}"]`).click();
    return row;
  };
  const expect = (row, key, on) => row.locator(`[role="switch"][data-key${key}][aria-checked="${on}"]`).waitFor();

  const flip = async (row, key, from, asks, label) => {
    await expect(row, key, from);
    await row.locator(`[role="switch"][data-key${key}]`).click();
    if (asks) {
      await row.locator('[data-key="ask|yes"]').waitFor();
      await shot(`${label}-asks`);
      await row.locator('[data-key="ask|yes"]').click();
    }
    await expect(row, key, !from);
    await shot(`${label}-${from ? 'withdrawn' : 'accepted'}`);
  };

  const cases = [
    ['project-no-session', 'chantier', 'projects', '$="/portail"', false, false],
    ['project-session', 'chantier', 'projects', '$="/facturation"', true, true],
    ['tool-no-session', 'reserve', 'tools', '^="tool|"', true, false],
    ['tool-session', 'atelier', 'tools', '^="tool|"', true, true],
  ];
  for (const [label, machine, name, key, on, asks] of cases) {
    await step(label, async () => {
      const row = await tab(machine, name);
      await flip(row, key, on, on && asks, label);
      await flip(row, key, !on, !on && asks, label);
    });
  }
}
