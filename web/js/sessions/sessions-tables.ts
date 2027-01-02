import type { SessionRow } from './sessions-shared.ts';
import type { MenuItemSpec } from '../core/menu-pure.ts';

import { tn, tp } from '../i18n/i18n-pure.ts';
import { modelBadge, h, doSessionName, when } from '../core/core.ts';
import { menuButton } from './session-actions.ts';
import { sessionUsageText, sessionUsageTitle } from './sessions-pure.ts';
import { endLabel, greyedMeta, nameTitle, originTitle, repo, ring } from './sessions-shared.ts';
import { originSign } from '../structures/structure-sign.ts';

export type EndedContext = {
  narrowed: () => boolean;
  nothing: (text: string) => HTMLElement;
  endedPageSize: number;
  getEndedPage: () => number;
  onMoreEnded: () => void;
  actionsList: (s: SessionRow) => Promise<{ title: string, items: Array<MenuItemSpec | '-'> }>;
};

function header(): HTMLElement {
  const cols = ['', tp('ss.col_session'), tp('ss.col_ended_at'), tp('ss.col_usage'), tp('ss.col_repo_model'), ''];
  return h('div', { class: 'ss-l ss-head', role: 'row' }, cols.map((c) => h('span', { role: 'columnheader', text: c })));
}

export function terminatedTable(ctx: EndedContext, lines: SessionRow[]): HTMLElement {
  if (!lines.length) return ctx.nothing(tp(ctx.narrowed() ? 'ss.empty_ended_search' : 'ss.empty_ended'));
  const visible = lines.slice(0, ctx.getEndedPage() * ctx.endedPageSize);
  const remainder = lines.length - visible.length;
  return h('div', { class: 'ss-ended-paged' },
    h('div', { class: 'ss-list surface terminees', role: 'table', 'aria-label': tp('ss.ended_table_aria') },
      header(), visible.map((s) => terminatedLine(ctx, s))),
    remainder > 0 ? h('button', { class: 'ss-more', type: 'button', text: tn('ss.plus_more', remainder),
      onclick: () => ctx.onMoreEnded() }) : null);
}

function terminatedLine(ctx: EndedContext, s: SessionRow): HTMLElement {
  const txtEnd = endLabel(s.end_reason);
  const usageText = sessionUsageText(s);
  return h('div', { class: 'ss-l terminee st-terminee', role: 'row', dataset: { id: String(s.id) } },
    h('span', { class: 'ss-c-slot' }),
    h('div', { class: 'ss-who' }, ring(s),
      h('div', { class: 'ss-who-t' },
        h('b', { class: 'ss-name', title: nameTitle(s), text: doSessionName(s) }, originSign(s)),
        h('small', { class: 'ss-neutral', title: originTitle(s), text: greyedMeta(s, null) }),
        h('small', { class: 'ss-neutral-m', text: [repo(s), usageText, `${txtEnd} ${when(s.ended_at)}`]
          .filter((x) => x != null && x !== '').join(' · ') }))),
    h('div', { class: 'ss-c-act' }, when(s.ended_at), s.end_reason === 'detached' ? null : h('small', { text: txtEnd })),
    h('div', { class: 'ss-c-usage', title: sessionUsageTitle(s) }, usageText || '—'),
    h('div', { class: 'ss-c-repo' }, h('b', { text: repo(s) }), modelBadge(s.model, s.effort, s)),
    h('span', { class: 'ss-c-menu' }, menuButton(doSessionName(s), () => ctx.actionsList(s))));
}
