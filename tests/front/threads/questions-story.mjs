import { createForYouGestures, dropCard, acceptRead, startRead } from '../../../web/js/for-you/for-you-gestures-pure.ts';
import { threadQuestionsPlan } from '../../../web/js/threads/thread-questions-pure.ts';
import { holdsRedraw } from '../../../web/js/messages/question-hold-pure.ts';
import { simulatedServer } from '../gesture-story.mjs';

export const TID = 7;
export const question = (id) => ({ request_id: id, thread_id: TID, content: `Question ${id}`, options: ['Yes', 'No'] });

export function questionsStory(ids = [1, 2]) {
  const server = simulatedServer();
  const state = { done: new Set(), gone: new Map(), seq: 0, inFlight: new Set(), sends: new Set(), failed: new Map(),
    data: { all_questions: ids.map(question), questions: ids.map(question), decks: [] } };
  const zones = new Map();
  const cards = new Map(ids.map((id) => [id, { waiting: false }]));
  const messages = new Map(ids.map((id) => [id, { request: { open: 1 } }]));
  const answersShown = new Set();
  const typed = (zone) => Boolean(zone.text.trim());

  function draw() {
    const plan = threadQuestionsPlan({
      threadId: TID, done: state.done, questions: state.data.all_questions,
      zones: [...zones].filter(([, zone]) => !zone.gone).map(([rid, zone]) => ({ rid, ...zone, typed: typed(zone) })),
      waiting: [...cards].filter(([, card]) => card.waiting).map(([rid]) => rid), requests: [...cards.keys()],
    });
    for (const rid of plan.calm) cards.get(rid).waiting = false;
    for (const rid of plan.drop) zones.delete(rid);
    for (const q of plan.add) {
      cards.get(q.request_id).waiting = true;
      zones.set(q.request_id, { sending: false, focused: false, veiled: false, gone: false, text: '' });
    }
  }

  function redraw(rid) {
    const zone = zones.get(rid);
    const seen = zone && !zone.gone ? { typed: typed(zone), focused: zone.focused, veiled: zone.veiled } : null;
    if (holdsRedraw(seen, messages.get(rid), state.done.has(rid))) return;
    zones.delete(rid);
    cards.get(rid).waiting = false;
    if (messages.get(rid).request.open === 0) answersShown.add(rid);
    draw();
  }

  async function press(rid) {
    const zone = zones.get(rid);
    const gesture = createForYouGestures(state, {
      post: (path, body) => server.answer({ path, body }),
      read: (path) => server.answer({ path }),
      viewer: () => 1,
      now: () => '2026-01-01T00:00:00Z',
      show: (effect) => {
        if (effect.type === 'sending') zone.sending = true;
        if (effect.type === 'not_sent') zone.sending = false;
        if (effect.type === 'settle') { zone.veiled = true; cards.get(rid).waiting = false; dropCard(state, rid); draw(); }
        if (effect.type === 'answer_sent') { cards.get(rid).waiting = false; state.done.add(rid); dropCard(state, rid); }
        if (effect.type === 'say_sent') { zone.gone = true; zone.sending = false; draw(); }
      },
    });
    zone.focused = false;
    await gesture({ type: 'answer_pressed', rid, options: [], text: zone.text, fixed: false });
    draw();
  }

  draw();
  return {
    server,
    press,
    redraw,
    settledElsewhere: (rid) => { messages.get(rid).request.open = 0; redraw(rid); },
    withdrawnElsewhere: (rid) => { messages.get(rid).removed_at = '2026-01-01T00:00:00Z'; redraw(rid); },
    dismiss: (rid) => { state.done.add(rid); zones.get(rid).gone = true; redraw(rid); },
    answerShown: (rid) => answersShown.has(rid),
    type: (rid, text) => { Object.assign(zones.get(rid), { text, focused: true }); },
    leave: (rid) => { zones.get(rid).focused = false; draw(); },
    read: (...listed) => {
      const seq = startRead(state);
      const left = acceptRead(state, seq, { questions: listed.map(question), decks: [], badge: listed.length });
      state.data = { ...state.data, questions: left.questions, all_questions: left.questions };
      draw();
    },
    zone: (rid) => zones.get(rid),
    shown: () => [...zones].filter(([, zone]) => !zone.gone).map(([rid]) => rid),
    waiting: () => [...cards].filter(([, card]) => card.waiting).map(([rid]) => rid),
  };
}
