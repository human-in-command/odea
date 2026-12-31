import { api, clear, errorBox, h, tag } from '../core/core.ts';
import { browserLines } from './account-pure.ts';
import type { BrowserLine } from './account-pure.ts';
import { errorStatus } from '../core/core-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';
import type { Reply } from '../../../tests/front/types/api.generated.js';

export async function loadBrowsers(zone: HTMLElement, notice?: string) {
  let data;
  try {
    data = await (api('GET', '/api/v3/ui/account/browsers') as Promise<Reply<'GET /api/v3/ui/account/browsers'>>);
  } catch (e) {
    if (errorStatus(e) !== 401) clear(zone).appendChild(errorBox(e));
    return;
  }
  const lines = browserLines(data.items || []);
  const msg = h('div', { class: 'pp-msg', role: 'status', text: notice || '' });
  const run = async (button: HTMLButtonElement, gesture: () => Promise<unknown>, done: string) => {
    button.disabled = true;
    try {
      await gesture();
      loadBrowsers(zone, done);
    } catch (e) {
      button.disabled = false;
      if (errorStatus(e) !== 401) clear(msg).appendChild(errorBox(e));
    }
  };
  const signOut = (line: BrowserLine) => {
    const button = h('button', { class: 'btn small', type: 'button', text: tp('admin.browser_sign_out'),
      onclick: () => run(button, () => ((
        api('DELETE', `/api/v3/ui/account/browsers/${line.id}`)) as Promise<Reply<'DELETE /api/v3/ui/account/browsers/{browser_id}'>>),
      tp('admin.browser_signed_out')) });
    return button;
  };
  const others = h('button', { class: 'btn small danger', type: 'button', text: tp('admin.browsers_sign_out_others'),
    onclick: () => run(others, () => (
      api('POST', '/api/v3/ui/account/browsers/sign-out-others') as Promise<Reply<'POST /api/v3/ui/account/browsers/sign-out-others'>>),
    tp('admin.browsers_others_signed_out')) });
  clear(zone).appendChild(h('div', { class: 'card cx-means-card' },
    h('div', { class: 'pp-title' }, tp('admin.browsers_title')),
    lines.map((line) => h('div', { class: 'pp-line' },
      h('div', { class: 'pp-who' }, h('b', { text: line.name, title: line.userAgent }), h('span', { class: 'faint', text: line.detail })),
      line.current ? tag(tp('admin.browser_current'), 'frais') : signOut(line))),
    lines.some((line) => !line.current) ? others : null,
    msg));
}
