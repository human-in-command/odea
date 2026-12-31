import { acceptRead, createForYouGestures, startRead } from '../../../web/js/for-you/for-you-gestures-pure.ts';
import { followingKey, redrawBlocked, selectionAfter } from '../../../web/js/for-you/for-you-pile-pure.ts';
import { friezeRows, NO_HISTORY, recordSettledQuestion } from '../../../web/js/for-you/for-you-frieze-pure.ts';
import { carouselPendingRows, carouselTrackRows } from '../../../web/js/for-you/for-you-shape-pure.ts';
import { deckEntries } from '../../../web/js/for-you/for-you-deck-pure.ts';
import { priorityOrder } from '../../../web/js/for-you/for-you-cadence-pure.ts';
import { simulatedServer } from '../gesture-story.mjs';

export const question = (id, extra = {}) => ({
  request_id: id, content: `Question ${id}`, options: ['Yes', 'No'], thread_id: 7, thread_subject: 'Subject',
  created_at: `2026-03-01T10:0${id}:00Z`, ...extra,
});

export const deck = (id, state = 'to_answer') => ({
  id, title: `Deck ${id}`, thread_id: 7, created_at: '2026-03-01T09:00:00Z', reader: { state },
});

const QUIET = {
  pressed: false, checkedOption: false, openConfirm: false, openMenu: false, unsavedText: false,
  swiping: false, sending: false, typing: false,
};

export function pileStory({ questions = [question(1), question(2), question(3)], decks = [] } = {}) {
  const server = simulatedServer();
  const seen = [];
  const drafts = new Map();
  const state = {
    done: new Set(), gone: new Map(), seq: 0, data: { questions, decks, badge: questions.length + decks.length },
    inFlight: new Set(), sends: new Set(), failed: new Map(),
  };
  let history = NO_HISTORY;
  let selected = null;

  const rows = () => friezeRows(history, {
    waiting: priorityOrder(state.data.questions, deckEntries(state.data)).reverse(), done: state.done, system: [],
  }, (group) => group);
  const pile = () => {
    const list = rows();
    return { list, pending: carouselPendingRows(list), track: carouselTrackRows(list) };
  };
  const select = () => {
    const { list, pending, track } = pile();
    selected = selectionAfter(list, track, pending, selected, false);
  };
  const following = (rid) => {
    const { pending, track } = pile();
    return followingKey(track, pending, selected, rid);
  };

  const gesture = createForYouGestures(state, {
    post: (path, body) => server.answer({ path, body }),
    read: (path) => server.answer({ path }),
    viewer: () => 1,
    now: () => '2026-03-01T12:00:00Z',
    following,
    show: (effect) => {
      seen.push(effect);
      if (effect.type === 'badge') state.data.badge = effect.count;
      if (effect.type === 'erase_draft') drafts.delete(effect.rid);
      if (effect.type === 'leave') selected = effect.next;
      if (effect.type === 'redraw_pile') select();
    },
  });

  async function withdraw(rid, settlement) {
    const asked = state.data.questions.find((q) => q.request_id === rid);
    const next = following(rid);
    await gesture({ type: 'withdrawn', rid, doneKey: rid });
    if (settlement) history = recordSettledQuestion(history, asked, settlement);
    if (next) selected = next;
    select();
  }

  async function answer(rid, { options = [], text = drafts.get(rid) ?? '' } = {}) {
    const from = seen.length;
    await gesture({ type: 'answer_pressed', rid, options, text, fixed: false });
    for (const effect of seen.slice(from)) {
      if (effect.type === 'answer_sent') await withdraw(rid, effect.settlement);
      if (effect.type === 'settle') await withdraw(rid);
    }
  }

  function read(next) {
    const seq = startRead(state);
    return (payload = next) => {
      const left = acceptRead(state, seq, structuredClone(payload));
      if (!left) return false;
      state.data = { ...payload, ...left };
      select();
      return true;
    };
  }

  select();
  return {
    state, server, drafts,
    answer, read,
    later: (rid) => gesture({ type: 'remind_pressed', rid, delay: '1h' }),
    deckGone: (id, thread) => gesture({ type: 'deck_gone', id, thread }),
    elsewhere: withdraw,
    open: (key) => { selected = key; },
    type: (rid, text) => drafts.set(rid, text),
    selected: () => selected,
    waiting: () => pile().pending.map((row) => row.key),
    badge: () => state.data.badge,
    busy: () => redrawBlocked({ ...QUIET, sending: !!state.sends.size }, undefined),
    rows: () => pile().list,
    calls: () => server.take().map(({ path, body }) => [path.replace('/api/v3/ui/', ''), body]),
    seen: () => seen.splice(0).map((effect) => effect.type),
  };
}
