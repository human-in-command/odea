import { clear, h, tag, when } from '../core/core.ts';
import { loginLine } from '../admin/logins-pure.ts';
import { stamp } from '../shell/state.ts';
import { tn, tp } from '../i18n/i18n-pure.ts';
import type { Reply } from '../../../tests/front/types/api.generated.js';

export function drawLoginJournal(zone: HTMLElement, data: Reply<'GET /api/v3/ui/logins'>) {
  clear(zone);
  const items = data.items || [];
  const failures = items.filter((l) => !l.ok).length;
  zone.appendChild(h('div', { class: 'section-title' },
    h('span', { text: tp('admin.connexions_title', { n: tn('admin.n_attempts', items.length), failed: failures ? tp('admin.connexions_failed', { n: tn('admin.n_failures', failures) }) : '' }) }),
    h('span', { class: 'sub', text: stamp() })));
  zone.appendChild(h('div', { class: 'faint cx-note', text: tp(data.all ? 'admin.connexions_note_all' : 'admin.connexions_note_mine') }));
  if (!items.length) {
    zone.appendChild(h('div', { class: 'empty', text: tp('admin.no_connexion') }));
    return;
  }
  const box = h('div', { class: 'card cx-journal' });
  items.forEach((l) => {
    const x = loginLine(l);
    box.appendChild(h('div', { class: `decision cx-line${x.ko ? ' ko' : ''}` },
      h('div', { class: 'row' },
        h('span', { class: 'mono cx-time', text: when(l.at) }),
        tag(x.status, x.ko ? 'warn' : 'frais'),
        h('span', { class: 'cx-who', text: x.who }),
        x.origin ? tag(x.origin, l.origin === 'public' ? 'equipe' : 'hors') : null,
        l.method === 'passkey' ? tag('passkey', 'hors') : null,
        l.created_by ? h('span', { class: 'faint', text: tp('connex.access_link_by', { login: l.created_by }) }) : null,
        x.newAddress ? tag(tp('admin.new_address'), 'tour') : null),
      x.ip || x.browser ? h('div', { class: 'meta' },
        h('span', { text: x.ip }),
        h('span', { text: x.browser, title: l.browser || '' })) : null));
  });
  zone.appendChild(box);
}
