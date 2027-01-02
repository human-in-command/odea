import { source } from '../../../web/js/structures/structure-source.ts';
import { EXAMPLE } from './structure-example.mjs';

export const server = { view: { id: 1, version: 1, documents: {}, crews: [], ...EXAMPLE }, calls: [] };

const answer = (view) => {
  server.view = view;
  return view;
};

Object.assign(source, {
  load: async () => server.view,
  create: async (structure) => answer({ id: 1, version: 1, state: 'draft', documents: {}, crews: [], structure }),
  version: async (id, number) => {
    server.calls.push(`version ${id} ${number}`);
    return server.followed || server.view;
  },
  versions: async () => [],
  figures: async (_, days) => ({ days, total: { agents: 0, waiting_requests: 0, current: { requests: 0, answers: 0, launches: 0, refusals: 0 }, previous: { requests: 0, answers: 0, launches: 0, refusals: 0 } }, seats: [] }),
  repositories: async () => ({}),
  archive: async (id, reason) => { server.calls.push(`archive ${id} ${reason}`); },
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
  resumeCrew: async (crew, liftAbsence) => { server.calls.push(`resume ${crew} ${Boolean(liftAbsence)}`); },
  save: async (view) => answer({ ...view, version: view.version + 1, state: 'draft' }),
  validate: async (view) => answer({ ...view, state: 'validated', validated_version: view.version }),
  saveLayout: async (view, layout) => {
    server.calls.push('layout');
    server.view = { ...server.view, structure: { ...server.view.structure, layout } };
  },
});
