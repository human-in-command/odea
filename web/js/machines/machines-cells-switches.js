/*
 * Odea v2 — machines-cells-switches.js:
 * The switches of a machine: its tools, rights and projects.
 *
 * Native ES module, no build tool; imported by machines-cells.js.
 */

import { api, h, toolName, when } from '../core/core.js';
import { tp } from '../i18n/i18n-pure.js';
import { repoSlot, trustedRoots } from './machines-pure.js';
import { launchesElsewhere, unreadAt } from './machines-view-pure.js';
import { folderName, trustOf } from './machines-board-pure.js';
import { action, unreadLine } from './machines-inventory.js';
import { CHOICES, SAID, changeable, noCell, onMachine, projectCost, toggle, toolCost, useTool, working } from './machines-cells-parts.js';
/** @typedef {import('./machines-cells-parts.js').BoardColumn} BoardColumn */
/** @typedef {import('./machines-cells-parts.js').BoardToolRow} BoardToolRow */
/** @typedef {import('./machines-cells-parts.js').CellsContext} CellsContext */

/**
 * Creates the interactive cell, menu, and inline detail renderers bound to the Machines controller.
 * @param {CellsContext} ctx
 */
/**
 * The tool switches of a machine: the tool cell, its switch and the questions asked before a cut.
 * @param {CellsContext} ctx
 */
export function createToolCells(ctx) {
  /**
   * @param {HTMLButtonElement} b
   * @param {HTMLElement} msg
   * @param {() => Promise<unknown>} call
   */
  function save(b, msg, call) {
    return action([b], msg, async () => { await call(); ctx.setFocusTarget(b.dataset.key || null); });
  }


  /**
   * @param {string} what
   * @param {HTMLElement | string | null} cost
   * @param {HTMLElement} msg
   * @param {HTMLButtonElement} b
   * @param {() => Promise<unknown>} call
   */
  function unuseQuestion(what, cost, msg, b, call) {
    const key = String(b.dataset.key);
    const back = () => { ctx.setAsking(null); ctx.redraw(); ctx.focusOn(key); };
    const no = h('button', { class: 'btn small', type: 'button', text: tp('common.cancel'), dataset: { key: 'ask|no' }, onclick: back });
    const yes = h('button', { class: 'btn small danger', type: 'button', text: tp('machines.unuse_do'), dataset: { key: 'ask|yes' } });
    yes.addEventListener('click', () => {
      ctx.setAsking(null);
      action([yes, no, b], msg, async () => { await call(); ctx.setFocusTarget(b.dataset.key || null); });
    });
    const box = h('div', { class: 'mb-sure', role: 'group', 'aria-label': tp('machines.unuse_ask', { quoi: what }) },
      h('p', null, h('b', { text: tp('machines.unuse_ask', { quoi: what }) }), ' ', cost), yes, no);
    box.addEventListener('keydown', (/** @type {KeyboardEvent} */ ev) => { if (ev.key === 'Escape') { ev.stopPropagation(); back(); } });
    msg.replaceChildren(box);
  }


  /**
   * A switch that asks before turning a tool or a project off when that stops working sessions.
   * @param {HTMLButtonElement} b
   * @param {boolean} on
   * @param {string} what
   * @param {HTMLElement} msg
   * @param {(next: boolean) => Promise<unknown>} call
   * @param {HTMLElement | string | null} cost
   * @returns {HTMLElement}
   */
  function wired(b, on, what, msg, call, cost) {
    const key = b.dataset.key;
    if (!on || !cost) {
      b.addEventListener('click', () => save(b, msg, () => call(!on)));
      return b;
    }
    b.addEventListener('click', () => { ctx.setAsking(String(key)); ctx.redraw(); ctx.focusOn('ask|no'); });
    if (ctx.getAsking() === key) unuseQuestion(what, cost, msg, b, () => call(false));
    return b;
  }


  /**
   * @param {BoardColumn} c
   * @param {BoardToolRow} row
   * @param {HTMLElement} msg
   * @returns {HTMLElement | null}
   */
  function toolSwitch(c, row, msg) {
    const cell = row.cells.get(c.id);
    if (!cell || cell.fixed || !changeable(c)) return null;
    const on = cell.state === 'on';
    const what = onMachine(toolName(row.tool), c);
    const b = toggle(on, what, `tool|${c.id}|${row.tool}`, msg, null, { title: `${what} · ${tp(SAID[on ? 'on' : 'off'])}` });
    return wired(b, on, what, msg, useTool(c, row.tool), toolCost(c, row.tool));
  }


  /**
   * @param {BoardColumn} c
   * @param {BoardToolRow} row
   * @param {HTMLElement} msg
   * @returns {HTMLElement | null}
   */
  function toolCell(c, row, msg) {
    const cell = row.cells.get(c.id);
    if (!cell) return noCell(c);
    const sw = toolSwitch(c, row, msg);
    if (sw) return sw;
    const state = cell.state === 'new' ? 'off' : cell.state;
    return h('span', { class: 'ml-cell-txt', text: tp(SAID[state]) });
  }

  return { save, wired, toolSwitch, toolCell };
}

/**
 * The rights switches of a machine: launch, trust and the project switch.
 * @param {CellsContext} ctx
 */
export function createRightCells(ctx) {
  const { save, wired } = createToolCells(ctx);
  /**
   * @param {BoardColumn} c
   * @param {HTMLElement} msg
   * @param {Array<{id?: string | number, mine?: boolean}> | null} machines
   * @returns {HTMLElement | null}
   */
  function launchCell(c, msg, machines) {
    const on = c.host ? launchesElsewhere(c.host, machines) : null;
    if (on === null) return null;
    return toggle(on, onMachine(tp('machines.right_launch'), c), `launch|${c.id}`, msg, c.mine ? (b) => save(b, msg,
      () => api('PUT', `/api/v3/ui/machines/${c.id}/launches-elsewhere`, { launches_elsewhere: !on })) : null,
    { title: tp('machines.launches_elsewhere') });
  }


  /**
   * @param {BoardColumn} c
   * @param {HTMLElement} msg
   * @returns {unknown}
   */
  function trustCell(c, msg) {
    const t = trustOf(c.host);
    if (!t) return unreadAt('folders', c.unread) ? unreadLine('folders') : null;
    const one = t.roots.length === 1;
    const on = t.state !== 'off';
    const where = t.state === 'partial' ? tp('machines.trust_in', { dossiers: t.trusted.map(folderName).join(', ') }) : null;
    return [toggle(on, onMachine(tp('machines.right_trust'), c), `trust|${c.id}`, msg, !changeable(c) ? null
      : one ? (b) => save(b, msg, () => api('POST', CHOICES, { machine_id: c.id, kind: 'trusted_root', key: t.roots[0].path,
        state: on ? 'excluded' : 'confirmed' }))
        : () => ctx.openMachineTab(c.id, 'rights'),
    { title: (t.trusted.length ? t.trusted : t.roots.map((r) => r.path)).join('\n'), partial: t.state === 'partial' }),
    where ? h('small', { class: 'ml-muted', text: where }) : null];
  }


  /**
   * @param {BoardColumn} c
   * @param {import('./machines-board-pure.js').BoardRepo} d
   * @param {HTMLElement} msg
   * @returns {HTMLElement}
   */
  function projectToggle(c, d, msg) {
    const what = onMachine(d.name || d.key || '', c);
    const slot = repoSlot(d, trustedRoots((c.host && c.host.inventory && c.host.inventory.roots) || []));
    const on = !!d.checked;
    if (!changeable(c)) {
      return h('span', { class: 'ml-cell-txt', text: tp(on ? 'machines.state_approved' : 'machines.state_excluded'), title: slot.aide });
    }
    const b = toggle(on, what, `repo|${c.id}|${d.key}`, msg, null, { title: [d.path, slot.aide].filter(Boolean).join('\n') });
    return wired(b, on, what, msg, (next) => api('POST', CHOICES,
      { machine_id: c.id, kind: 'repository', key: d.key, state: next ? 'confirmed' : 'excluded' }),
    projectCost(c, d.name || d.key || ''));
  }

  return { launchCell, trustCell, projectToggle };
}
