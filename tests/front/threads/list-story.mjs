import { createListGestures, shownSections } from '../../../web/js/threads/thread-list-gestures-pure.ts';
import { simulatedServer } from '../gesture-story.mjs';

const nameOf = (participant) => [participant.name];
export const page = (...items) => ({ items, total: items.length, complete: true, unread: [] });
export const thread = (id, extra) => ({ id, state: 'open', subject: `thread ${id}`, mine: true,
  last_activity_at: new Date(Date.now() - id * 60_000).toISOString(), ...extra });

export function listStory({ folded = [] } = {}) {
  const server = simulatedServer();
  const stored = new Map(folded.map((key) => [key, true]));
  const screen = { filter: 'ouverts', scope: 'tous', scopes: false, field: '', drawn: 0, opened: 0, error: null };
  const list = createListGestures({
    read: async (paths) => {
      const pages = [];
      for (const path of paths) pages.push(await server.answer({ path }));
      return page(...pages.flatMap((answer) => answer.items ?? []));
    },
    markFilter: (filter) => { screen.filter = filter; },
    markScope: (scope) => { screen.scope = scope; },
    showScopes: (shared) => { screen.scopes = shared; },
    showError: (error) => { screen.error = error.message; },
    draw: () => { screen.drawn += 1; screen.error = null; },
    repaint: () => {},
    clearSearch: () => { screen.field = ''; },
    openThread: () => { screen.opened += 1; },
    saveFold: (key, value) => { stored.set(key, value); },
  });
  const sections = () => shownSections(list.state.items, { search: list.state.search, nowMs: Date.now(), nameOf,
    takesPart: (one) => one.mine, isUnread: () => false, folded: (section) => stored.get(section.key) ?? false });
  return {
    server,
    screen,
    send: list.send,
    type: (text) => { screen.field = text; return list.send({ type: 'search_typed', text }); },
    escape: () => list.send({ type: 'search_escaped', field: screen.field }),
    press: (key) => list.send({ type: 'section_pressed', key,
      folded: sections().find((section) => section.key === key).folded }),
    paths: () => server.take().map((call) => call.path),
    shown: () => sections().map((section) => [section.key, section.folded ? 'folded' : section.items.map((one) => one.id)]),
  };
}
