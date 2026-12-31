import { sendChecked, type Failed, type Outcome } from './for-you-send-pure.ts';
import { withoutGone } from './for-you-pure.ts';

export type ForYouData = import('./for-you-sections-pure.ts').ForYouData;
export type Payload = import('./for-you-sections-pure.ts').Payload;
export type AnswerReply = import('../../../tests/front/types/api.generated.js').UiQuestionAnswerJSON;

export type AnswerBody = { request_id: number, options?: number[], body?: string };
export type Answer = { rid: number, options: number[], text: string, fixed: boolean };

export type Settlement = {
  answer_options?: number[], answer_text?: string, answered_at: string,
  answer_mode?: NonNullable<AnswerReply['answer_state']>['mode'], answer_state?: NonNullable<AnswerReply['answer_state']>,
};

export type PileState = { done: Set<number | string>, gone: Map<number, number>, seq: number, data: ForYouData | null };
export type AnswerState = PileState & { inFlight: Set<number>, sends: Set<string>, failed: Map<number, Failed> };

export type ForYouEvent =
  | ({ type: 'answer_pressed' } & Answer)
  | ({ type: 'answer_returned', outcome: Outcome<AnswerReply | null | undefined>, at: string } & Answer)
  | { type: 'remind_pressed', rid: number, delay: string }
  | { type: 'remind_confirmed', rid: number, next: string | null }
  | { type: 'remind_refused', refusal: unknown }
  | { type: 'withdrawn', rid: number, doneKey: number | string }
  | { type: 'deck_gone', id: number, thread: number | null | undefined };

export type ForYouEffect =
  | { type: 'ask_pick' }
  | { type: 'sending' }
  | { type: 'post_answer', answer: Answer, body: AnswerBody, checkFirst: boolean }
  | { type: 'not_sent' }
  | { type: 'settle', rid: number }
  | { type: 'show_failure', rid: number }
  | { type: 'answer_sent', rid: number, settlement: Settlement }
  | { type: 'erase_draft', rid: number }
  | { type: 'say_sent', rid: number }
  | { type: 'post_remind', rid: number, delay: string }
  | { type: 'leave', next: string }
  | { type: 'redraw_pile' }
  | { type: 'remind_error', refusal: unknown }
  | { type: 'badge', count: number };

export function dropCard(state: PileState, rid: number): ForYouEffect[] {
  state.gone.set(rid, state.seq);
  const data = state.data;
  if (!data) return [];
  const left = withoutGone(data, (id) => id === rid);
  data.questions = left.questions as ForYouData['questions'];
  data.decks = left.decks as ForYouData['decks'];
  if (Array.isArray(data.all_questions)) data.all_questions = data.all_questions.filter((q) => q.request_id !== rid);
  return left.badge == null ? [] : [{ type: 'badge', count: left.badge as number }];
}

export function startRead(state: PileState): number {
  return ++state.seq;
}

export function acceptRead(state: PileState, seq: number, data: Payload): ReturnType<typeof withoutGone> | null {
  if (seq !== state.seq) return null;
  for (const [rid, last] of state.gone) if (last < seq) state.gone.delete(rid);
  return withoutGone(data, (id) => state.done.has(id) || state.gone.has(id));
}

function pressed(state: AnswerState, answer: Answer): ForYouEffect[] {
  const { rid, options, text } = answer;
  if (state.done.has(rid) || state.inFlight.has(rid)) return [];
  if (!options.length && !text) return [{ type: 'ask_pick' }];
  state.inFlight.add(rid);
  state.sends.add(`answer-${rid}`);
  const body: AnswerBody = { request_id: rid };
  if (options.length) body.options = options;
  if (text) body.body = text;
  return [{ type: 'sending' }, { type: 'post_answer', answer, body, checkFirst: state.failed.has(rid) }];
}

function settlementOf(event: Extract<ForYouEvent, { type: 'answer_returned' }>, reply: AnswerReply | null | undefined): Settlement {
  const serverOptions = reply?.request?.options;
  return {
    answer_options: Array.isArray(serverOptions) && serverOptions.length ? serverOptions : (event.options.length ? event.options : undefined),
    answer_text: reply?.request?.text || event.text || undefined,
    answered_at: reply?.request?.answered_at || event.at,
    ...(reply?.answer_state ? { answer_mode: reply.answer_state.mode, answer_state: reply.answer_state } : {}),
  };
}

function returned(state: AnswerState, event: Extract<ForYouEvent, { type: 'answer_returned' }>): ForYouEffect[] {
  const { rid, outcome } = event;
  state.inFlight.delete(rid);
  state.sends.delete(`answer-${rid}`);
  if (outcome.state === 'sent') {
    state.failed.delete(rid);
    return [{ type: 'answer_sent', rid, settlement: settlementOf(event, outcome.response) }, { type: 'erase_draft', rid }, { type: 'say_sent', rid }];
  }
  if (outcome.state === 'settled') {
    state.failed.delete(rid);
    return [{ type: 'not_sent' }, { type: 'settle', rid }];
  }
  if (outcome.state !== 'failed') return [{ type: 'not_sent' }];
  state.failed.set(rid, { kind: outcome.kind, error: outcome.error, fixed: event.fixed });
  return [{ type: 'not_sent' }, { type: 'show_failure', rid }];
}

export function forYouStep(state: AnswerState, event: ForYouEvent): ForYouEffect[] {
  switch (event.type) {
    case 'answer_pressed':
      return pressed(state, event);
    case 'answer_returned':
      return returned(state, event);
    case 'remind_pressed':
      return [{ type: 'post_remind', rid: event.rid, delay: event.delay }];
    case 'remind_confirmed':
      return [...dropCard(state, event.rid), event.next ? { type: 'leave', next: event.next } : { type: 'redraw_pile' }];
    case 'remind_refused':
      return [{ type: 'remind_error', refusal: event.refusal }];
    case 'withdrawn':
      state.done.add(event.doneKey);
      return dropCard(state, event.rid);
    case 'deck_gone': {
      const deck = state.data?.decks?.find((d) => d.id === event.id);
      if (deck && event.thread != null && event.thread !== deck.thread_id && event.thread !== deck.origin_thread_id) return [];
      return [...dropCard(state, -event.id), { type: 'redraw_pile' }];
    }
  }
}

export type ForYouPorts = {
  post?: (path: string, body: object) => Promise<unknown>,
  read?: (path: string) => Promise<unknown>,
  viewer?: () => number | null,
  now?: () => string,
  following?: (rid: number) => string | null,
  show: (effect: Exclude<ForYouEffect, { type: 'post_answer' | 'post_remind' }>) => void,
};

export function createForYouGestures(state: AnswerState, ports: ForYouPorts): (event: ForYouEvent) => Promise<void> {
  const run = async (event: ForYouEvent): Promise<void> => {
    for (const effect of forYouStep(state, event)) await perform(effect);
  };

  async function perform(effect: ForYouEffect): Promise<void> {
    if (effect.type === 'post_answer') {
      const { answer, body, checkFirst } = effect;
      const outcome = await sendChecked({
        failed: checkFirst,
        post: () => ports.post!('/api/v3/ui/answer', body) as Promise<AnswerReply | null | undefined>,
        read: () => ports.read!(`/api/v3/ui/requests/${answer.rid}`),
        viewerUserId: ports.viewer?.() ?? null,
      });
      return run({ ...answer, type: 'answer_returned', outcome, at: ports.now!() });
    }
    if (effect.type === 'post_remind') {
      try {
        await ports.post!('/api/v3/ui/remind', { request_id: effect.rid, delay: effect.delay });
      } catch (refusal) {
        return run({ type: 'remind_refused', refusal });
      }
      return run({ type: 'remind_confirmed', rid: effect.rid, next: ports.following?.(effect.rid) ?? null });
    }
    ports.show(effect);
  }

  return run;
}
