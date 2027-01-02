import { source } from '../../../web/js/structures/structure-source.ts';
import { EXAMPLE } from './structure-example.mjs';

export const server = { view: { id: 1, version: 1, documents: {}, crews: [], ...EXAMPLE }, calls: [] };

const answer = (view) => {
  server.view = view;
  return view;
};

Object.assign(source, {
  load: async () => server.view,
  list: async () => [{ id: server.view.id, name: server.view.structure.name, state: server.view.state, version: server.view.version, crews: (server.view.crews || []).length }],
  create: async (structure) => answer({ id: 1, version: 1, state: 'draft', documents: {}, crews: [], structure }),
  version: async (id, number) => {
    server.calls.push(`version ${id} ${number}`);
    return server.followed || server.view;
  },
  versions: async () => [],
  figures: async (_, days) => ({ days, total: { agents: 0, waiting_requests: 0, current: { requests: 0, answers: 0, launches: 0, refusals: 0 }, previous: { requests: 0, answers: 0, launches: 0, refusals: 0 } }, seats: [] }),
  repositories: async () => ({}),
  archive: async (id, reason, dissolveOnlyCrew) => {
    server.calls.push(dissolveOnlyCrew ? `archive ${id} ${reason} dissolve` : `archive ${id} ${reason}`);
  },
  restore: async (id) => { server.calls.push(`restore ${id}`); },
  archiveReason: async () => '',
  library: async () => [],
  running: async () => server.running || [],
  place: async (crew, seat, session) => { server.calls.push(`place ${crew} ${seat} ${session}`); },
  unseat: async (crew, seat, session) => { server.calls.push(`unseat ${crew} ${seat} ${session}`); },
  fillCrew: async (crew) => {
    server.calls.push(`fill ${crew}`);
    return { ...server.view, fill: { crew_id: crew, seats: [] } };
  },
  installCrew: async (id, install) => {
    server.calls.push(`install ${id} ${install.name}`);
    const nextId = Math.max(0, ...(server.view.crews || []).map((crew) => crew.id)) + 1;
    const added = { id: nextId, name: install.name, version: install.version, mode: install.mode, holders: {}, ...(install.repository_id !== undefined ? { repository_id: install.repository_id } : {}) };
    server.view = { ...server.view, crews: [...(server.view.crews || []), added] };
    return server.view;
  },
  removalPreview: async (crew) => {
    server.calls.push(`removal-preview ${crew}`);
    const found = (server.view.crews || []).find((item) => item.id === crew);
    return {
      crew_id: crew,
      crew_name: found?.name || `#${crew}`,
      structure_id: server.view.id,
      structure_name: server.view.structure.name,
      active_crew_count: (server.view.crews || []).length,
      waiting_removal: found?.waiting_change?.gesture === 'remove',
      stopping_sessions: [],
      freed_sessions: [],
      closing_threads: [],
      detached_threads: [],
      pending_agreements: 0,
      open_requests: 0,
      scheduled_wakeups: 0,
      offline_machines: [],
    };
  },
  removeCrew: async (crew, body) => {
    server.calls.push(`remove ${crew} ${Boolean(body?.apply_now)}`);
    return server.view;
  },
  cancelWaiting: async (crew) => {
    server.calls.push(`cancel-waiting ${crew}`);
    return server.view;
  },
  switchMode: async (crew, mode) => {
    server.calls.push(`mode ${crew} ${mode}`);
    return server.view;
  },
  pauseCrew: async (crew) => {
    server.calls.push(`pause ${crew}`);
    return server.view;
  },
  resumeCrew: async (crew, liftAbsence) => {
    server.calls.push(`resume ${crew} ${Boolean(liftAbsence)}`);
    return server.view;
  },
  replaceCrew: async (crew, body) => {
    server.calls.push(`replace ${crew} ${body.structure_id}@${body.version} ${Boolean(body.apply_now)}`);
    return server.view;
  },
  setCrewDocuments: async (crew, documents) => {
    server.calls.push(`crew-docs ${crew} ${JSON.stringify(documents)}`);
    return server.view;
  },
  save: async (view) => answer({ ...view, version: view.version + 1, state: 'draft' }),
  validate: async (view) => answer({ ...view, state: 'validated', validated_version: view.version }),
  saveLayout: async (view, layout) => {
    server.calls.push('layout');
    server.view = { ...server.view, structure: { ...server.view.structure, layout } };
  },
});
