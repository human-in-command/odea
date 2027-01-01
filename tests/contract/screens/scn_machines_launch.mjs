const PALETTES = ['editorial', 'sideral'];
const MACHINE = 'bench-laptop';
const TOOL = 'claude-code';

const CASES = [
  { name: 'tous', expect: 'all', tool: 'confirmed', repos: ['confirmed', 'confirmed'] },
  { name: 'une-partie', expect: 'some', tool: 'confirmed', repos: ['confirmed', 'excluded'] },
  { name: 'aucun', expect: 'none', tool: 'excluded', repos: ['confirmed', 'confirmed'] },
];

export default async function scenario({ page, seed, step, shot, open, api, note, variant }) {
  if (variant.lang !== 'fr') return;
  const headers = seed.base.owner;
  const row = async () => {
    const res = await api('GET', '/api/v3/machines', undefined, headers);
    return (res.body?.machines || []).find((item) => item.machine === MACHINE);
  };
  const machineId = (await row()).id;
  const choose = async (kind, key, state) => {
    const res = await api('POST', '/api/v3/ui/machines/choices',
      { machine_id: machineId, kind, key, state }, headers);
    if (res.status >= 300) throw new Error(`choice ${kind} ${key}: HTTP ${res.status}`);
  };
  const waitFor = async (expect) => {
    for (let tries = 0; tries < 40; tries += 1) {
      if ((await row())?.launch_state === expect) return;
      await page.waitForTimeout(500);
    }
    const seen = await row();
    const state = {
      launch_state: seen?.launch_state ?? null,
      launchable_projects: seen?.launchable_projects ?? null,
      counted_projects: seen?.counted_projects ?? null,
      installations: (seen?.installations || []).map((item) => item.tool),
      unread: seen?.unread ?? null,
    };
    throw new Error(`launch_state ${expect} not reached: ${JSON.stringify(state)}`);
  };
  const showMachines = async () => {
    await open('/');
    const tab = page.locator('nav.nav .tab[data-view="postes"]');
    if (await tab.isVisible()) {
      await tab.click();
    } else {
      await page.click('#plus-btn');
      await page.click('#plus-pop [data-view="postes"]');
    }
    await page.locator('#view-postes').waitFor();
  };

  for (const palette of PALETTES) {
    for (const item of CASES) {
      const name = `${item.name}-${palette}`;
      await step(name, async () => {
        await choose('tool', TOOL, item.tool);
        await choose('repository', seed.base.repos[0], item.repos[0]);
        await choose('repository', seed.base.repos[1], item.repos[1]);
        try {
          await waitFor(item.expect);
        } catch (error) {
          await open('/');
          await showMachines();
          await shot(`${name}-etat`);
          throw error;
        }
        await open('/');
        await page.evaluate((value) => localStorage.setItem('odea.palette', value), palette);
        await showMachines();
        const line = await page.locator('#view-postes .ml-launch-btn').first().textContent().catch(() => null);
        note(`${name}: ${line ?? 'no launch line shown'}`);
        await shot(name);
      });
    }
  }
}
