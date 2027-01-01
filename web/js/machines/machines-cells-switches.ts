
import { api, h, toolName, when } from '../core/core.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { repoSlot, trustedRoots } from './machines-pure.ts';
import { launchesElsewhere, unreadAt } from './machines-view-pure.ts';
import { folderName, trustOf } from './machines-board-pure.ts';
import type { BoardRepo } from './machines-board-pure.ts';
import { action, unreadLine } from './machines-inventory.ts';
import { CHOICES, SAID, changeable, noCell, onMachine, projectCost, toggle, toolCost, useTool, working } from './machines-cells-parts.ts';
import type { BoardColumn, BoardToolRow, CellsContext } from './machines-cells-parts.ts';

type Words = { question: string, confirm: string };

const unuseWords = (what: string): Words => ({ question: tp('machines.unuse_ask', { quoi: what }), confirm: tp('machines.unuse_do') });

export function createToolCells(ctx: CellsContext) {
  const save = ctx.save;


  function unuseQuestion(words: Words, cost: HTMLElement | string | null, msg: HTMLElement, b: HTMLButtonElement, call: () => Promise<unknown>) {
    const key = String(b.dataset.key);
    const back = () => { ctx.setAsking(null); ctx.redraw(); ctx.focusOn(key); };
    const no = h('button', { class: 'btn small', type: 'button', text: tp('common.cancel'), dataset: { key: 'ask|no' }, onclick: back });
    const yes = h('button', { class: 'btn small danger', type: 'button', text: words.confirm, dataset: { key: 'ask|yes' } });
    yes.addEventListener('click', () => {
      ctx.setAsking(null);
      action([yes, no, b], msg, async () => { await call(); ctx.setFocusTarget(b.dataset.key || null); });
    });
    const box = h('div', { class: 'mb-sure', role: 'group', 'aria-label': words.question },
      h('p', null, h('b', { text: words.question }), ' ', cost), yes, no);
    box.addEventListener('keydown', (ev: KeyboardEvent) => { if (ev.key === 'Escape') { ev.stopPropagation(); back(); } });
    msg.replaceChildren(box);
  }


  function wired(b: HTMLButtonElement, on: boolean, words: Words, msg: HTMLElement, call: (next: boolean) => Promise<unknown>, cost: HTMLElement | string | null): HTMLElement {
    b.disabled = false;
    const key = b.dataset.key;
    if (!on || !cost) {
      b.addEventListener('click', () => save(b, msg, () => call(!on)));
      return b;
    }
    b.addEventListener('click', () => { ctx.setAsking(String(key)); ctx.redraw(); ctx.focusOn('ask|no'); });
    if (ctx.getAsking() === key) unuseQuestion(words, cost, msg, b, () => call(false));
    return b;
  }


  function toolSwitch(c: BoardColumn, row: BoardToolRow, msg: HTMLElement): HTMLElement | null {
    const cell = row.cells.get(c.id);
    if (!cell || cell.fixed || !changeable(c)) return null;
    const on = cell.state === 'on';
    const what = onMachine(toolName(row.tool), c);
    const b = toggle(on, what, `tool|${c.id}|${row.tool}`, msg, null, { title: `${what} · ${tp(SAID[on ? 'on' : 'off'])}` });
    return wired(b, on, unuseWords(what), msg, useTool(c, row.tool), toolCost(c, row.tool));
  }


  function toolCell(c: BoardColumn, row: BoardToolRow, msg: HTMLElement): HTMLElement | null {
    const cell = row.cells.get(c.id);
    if (!cell) return noCell(c);
    const sw = toolSwitch(c, row, msg);
    if (sw) return sw;
    const state = cell.state === 'new' ? 'off' : cell.state;
    return h('span', { class: 'ml-cell-txt', text: tp(SAID[state]) });
  }

  return { save, wired, toolSwitch, toolCell };
}

export function createRightCells(ctx: CellsContext) {
  const { save, wired } = createToolCells(ctx);
  function launchCell(c: BoardColumn, msg: HTMLElement, machines: Array<{id?: string | number, mine?: boolean}> | null): HTMLElement | null {
    const on = c.host ? launchesElsewhere(c.host, machines) : null;
    if (on === null) return null;
    return toggle(on, onMachine(tp('machines.right_launch'), c), `launch|${c.id}`, msg, c.mine ? (b) => save(b, msg,
      () => api('PUT', `/api/v3/ui/machines/${c.id}/launches-elsewhere`, { launches_elsewhere: !on })) : null,
    { title: tp('machines.launches_elsewhere') });
  }


  function trustCell(c: BoardColumn, msg: HTMLElement): unknown {
    const t = trustOf(c.host);
    if (!t) return unreadAt('folders', c.unread) ? unreadLine('folders') : null;
    const one = t.roots.length === 1;
    const on = t.state !== 'off';
    const where = t.state === 'partial' ? tp('machines.trust_in', { dossiers: t.trusted.map(folderName).join(', ') }) : null;
    return [toggle(on, onMachine(tp('machines.right_trust'), c), `trust|${c.id}`, msg, !changeable(c) ? null
      : one ? (b) => save(b, msg, () => api('POST', CHOICES, { machine_id: c.id, kind: 'trusted_root', key: t.roots[0].path,
        state: on ? 'excluded' : 'confirmed' }))
        : () => ctx.openMachine(c.id),
    { title: (t.trusted.length ? t.trusted : t.roots.map((r) => r.path)).join('\n'), partial: t.state === 'partial' }),
    where ? h('small', { class: 'ml-muted', text: where }) : null];
  }


  function projectToggle(c: BoardColumn, d: BoardRepo, msg: HTMLElement): HTMLElement {
    const what = onMachine(d.name || d.key || '', c);
    const slot = repoSlot(d, trustedRoots((c.host && c.host.inventory && c.host.inventory.roots) || []));
    const on = !!d.checked;
    if (!changeable(c)) {
      return h('span', { class: 'ml-cell-txt', text: tp(on ? 'machines.state_approved' : 'machines.state_excluded'), title: slot.aide });
    }
    const b = toggle(on, what, `repo|${c.id}|${d.key}`, msg, null, { title: [d.path, slot.aide].filter(Boolean).join('\n') });
    return wired(b, on, { question: tp('machines.card_stop_ask', { project: d.name || d.key }), confirm: tp('machines.card_stop_do') }, msg, (next) => api('POST', CHOICES,
      { machine_id: c.id, kind: 'repository', key: d.key, state: next ? 'confirmed' : 'excluded' }),
    projectCost(c, d.name || d.key || ''));
  }

  return { launchCell, trustCell, projectToggle };
}
