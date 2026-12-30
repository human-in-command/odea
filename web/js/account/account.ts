import { $, api, clear, errorBox, h } from '../core/core.ts';
import { errorStatus, missedTick } from '../core/core-pure.ts';
import type { ReadOptions } from '../core/core-pure.ts';
import { loadBrowsers } from './account-browsers.ts';
import { loadMeans } from './account-factors.ts';
import { loadProfile } from './account-profile.ts';
import { drawLoginJournal } from './login-journal.ts';
import type { Reply } from '../../../tests/front/types/api.generated.js';

export async function loadAccount(opts?: ReadOptions) {
  const view = $('#view-account');
  let profile = $('.cx-profil', view);
  let means = $('.cx-moyens', view);
  let browsers = $('.cx-navigateurs', view);
  let journal = $('.cx-journal-zone', view);
  if (!profile || !means || !browsers || !journal) {
    clear(view);
    profile = view.appendChild(h('div', { class: 'cx-profil' }));
    means = view.appendChild(h('div', { class: 'cx-moyens' }));
    browsers = view.appendChild(h('div', { class: 'cx-navigateurs' }));
    journal = view.appendChild(h('div', { class: 'cx-journal-zone' }));
  }
  const zone = browsers;
  if (!opts || !profile.childNodes.length) loadProfile(profile);
  if (!opts || !means.childNodes.length) loadMeans(means, () => loadBrowsers(zone));
  if (!opts || !browsers.childNodes.length) loadBrowsers(browsers);
  try {
    const data = await (api('GET', '/api/v3/ui/logins?scope=mine&limit=200', undefined, opts) as Promise<Reply<'GET /api/v3/ui/logins'>>);
    drawLoginJournal(journal, data);
  } catch (e) {
    if (missedTick(e)) return;
    if (errorStatus(e) !== 401) clear(journal).appendChild(errorBox(e));
  }
}
