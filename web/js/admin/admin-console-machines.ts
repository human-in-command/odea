import { $, ago, clear, h, machineLabel, tag } from '../core/core.ts';
import { admT, filterMachines } from './admin-console-pure.ts';
import type { AdmData, AdmMachine } from './admin-console-pure.ts';

const controls = { query: '', filter: 'all' };
let machines: AdmMachine[] = [];

export function drawMachinesTab(panel: HTMLElement, data: AdmData) {
  machines = data.overview.machines;
  if (!panel.firstChild) mount(panel);
  redraw(panel);
}

function mount(panel: HTMLElement) {
  const query = h('input', { type: 'search', class: 'adm-search', 'data-adm-query': '',
    placeholder: admT('adm.search_ph'), value: controls.query,
    'aria-label': admT('adm.search_ph'),
    oninput: (ev: Event) => { controls.query = (ev.currentTarget as HTMLInputElement).value; redraw(panel); } });
  const seg = h('div', { class: 'seg adm-seg', role: 'group', 'aria-label': admT('adm.machines') },
    ['all', 'online', 'retired'].map((f) => h('button', {
      type: 'button', class: controls.filter === f ? 'on' : '',
      'aria-pressed': controls.filter === f ? 'true' : 'false',
      onclick: (ev: Event) => {
        controls.filter = f;
        const target = (ev.currentTarget as HTMLElement);
        for (const b of ((target.parentNode?.children || []) as HTMLCollectionOf<Element>)) {
          b.classList.toggle('on', b === target);
          b.setAttribute('aria-pressed', b === target ? 'true' : 'false');
        }
        redraw(panel);
      } },
    admT('adm.machines_' + f))));
  panel.appendChild(h('section', { class: 'panel adm-section', 'aria-label': admT('adm.machines') },
    h('div', { class: 'section-title' }, h('span', { text: admT('adm.machines') })),
    h('div', { class: 'adm-controls' }, query),
    seg,
    h('div', { 'data-adm-zone': 'machines' })));
}

function redraw(panel: HTMLElement) {
  const shown = filterMachines(machines, controls);
  clear($('[data-adm-zone="machines"]', panel) as HTMLElement).appendChild(shown.length
    ? h('div', { class: 'adm-list' }, shown.map(machineLine))
    : h('div', { class: 'empty', text: admT('adm.empty_machines') }));
}

function machineLine(m: AdmMachine) {
  return h('div', { class: 'adm-row' },
    machineLabel(m.name),
    m.retired ? tag(admT('adm.machine_retired'), 'warn')
      : tag(admT(m.online ? 'adm.machine_online' : 'adm.machine_offline'),
        m.online ? 'frais' : 'faint'),
    h('span', { class: 'adm-faint faint', text: m.owner_login || '—' }),
    h('span', { class: 'adm-when faint',
      text: m.last_seen_at ? admT('adm.machine_seen', { quand: ago(m.last_seen_at) }) : admT('adm.machine_never') }));
}
