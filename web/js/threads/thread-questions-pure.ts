export type QuestionZone = { rid: number, sending: boolean, focused: boolean, typed: boolean };

export type ThreadQuestionsSeen<Q> = {
  threadId: number, questions: Q[], done: { has: (rid: number) => boolean },
  zones: QuestionZone[], waiting: number[], requests: number[],
};

export function threadQuestionsPlan<Q extends { thread_id?: number | null, request_id: number }>(seen: ThreadQuestionsSeen<Q>) {
  const open = seen.questions.filter((q) => q.thread_id === seen.threadId && !seen.done.has(q.request_id));
  const listed = new Set(open.map((q) => q.request_id));
  const gone = seen.zones.filter((zone) => !listed.has(zone.rid) && !zone.sending);
  const sending = new Set(seen.zones.filter((zone) => zone.sending).map((zone) => zone.rid));
  const held = new Set(seen.zones.map((zone) => zone.rid));
  const calm = new Set([...gone.map((zone) => zone.rid), ...seen.waiting.filter((rid) => !listed.has(rid) && !sending.has(rid))]);
  return {
    calm: [...calm],
    drop: gone.filter((zone) => !zone.focused && !(zone.typed && !seen.done.has(zone.rid))).map((zone) => zone.rid),
    add: open.filter((q) => seen.requests.includes(q.request_id) && !held.has(q.request_id)),
  };
}
