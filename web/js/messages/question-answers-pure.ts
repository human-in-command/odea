export type QuestionAnswerMode = import('../../../tests/front/types/api.generated.js').Apiv3QuestionAnswerMode;
export type QuestionAnswerState = import('../../../tests/front/types/api.generated.js').Apiv3QuestionAnswerState;
export type QuestionRecipientAnswer = import('../../../tests/front/types/api.generated.js').Apiv3QuestionRecipientAnswer;
export type QuestionMissingPerson = import('../../../tests/front/types/api.generated.js').Apiv3QuestionMissingPerson;

export interface EachAnswerOptionView {
  index: number;
  letter: string;
  label: string;
}

export interface EachAnswerEntryView {
  agentId: number;
  userId: number | null;
  name: string;
  handle: string;
  answeredAt: string;
  options: EachAnswerOptionView[];
  text: string;
  automatic: boolean;
}

export interface EachPersonView {
  agentId: number;
  userId: number | null;
  name: string;
  handle: string;
  leftAt: string | null;
}

export interface EachAnswerSummaryView {
  settled: boolean;
  answeredCount: number;
  expectedCount: number;
  answers: EachAnswerEntryView[];
  missing: EachPersonView[];
  left: EachPersonView[];
  closed: EachPersonView[];
}

export function isEachAnswerState(state: QuestionAnswerState | null | undefined): state is QuestionAnswerState {
  return Boolean(state && state.mode === 'each');
}

export function personLabel(person: Pick<QuestionMissingPerson, 'name' | 'handle'> | null | undefined): string {
  if (!person) return '';
  const name = String(person.name || '').trim();
  if (name) return name;
  return String(person.handle || '').trim();
}

export function extractOptionLabels(rawOptions: unknown): string[] {
  if (!Array.isArray(rawOptions)) return [];
  return rawOptions.map((item) => {
    if (typeof item === 'string') return item.trim();
    const named = item as { label?: unknown; text?: unknown; title?: unknown } | null;
    if (named && typeof named === 'object') {
      const value = named.label ?? named.text ?? named.title;
      if (value != null) return String(value).trim();
    }
    return item == null ? '' : String(item).trim();
  });
}

function toPersonView(person: QuestionMissingPerson): EachPersonView {
  return {
    agentId: person.agent_id,
    userId: person.user_id ?? null,
    name: personLabel(person),
    handle: String(person.handle || '').trim(),
    leftAt: person.left_at ? String(person.left_at) : null,
  };
}

function toAnswerEntryView(entry: QuestionRecipientAnswer, optionLabels: readonly string[]): EachAnswerEntryView {
  const options: EachAnswerOptionView[] = [];
  for (const idx of entry.options || []) {
    if (!Number.isInteger(idx) || idx < 0) continue;
    options.push({
      index: idx,
      letter: String.fromCharCode(65 + idx),
      label: idx < optionLabels.length ? optionLabels[idx] : '',
    });
  }
  const writtenText = String(entry.text || '').trim();
  const fallbackResult = options.length === 0 && !writtenText ? String(entry.result || '').trim() : '';
  return {
    agentId: entry.agent_id,
    userId: entry.user_id ?? null,
    name: personLabel(entry),
    handle: String(entry.handle || '').trim(),
    answeredAt: String(entry.answered_at || ''),
    options,
    text: writtenText || fallbackResult,
    automatic: entry.automatic === true,
  };
}

export function buildEachAnswerView(
  state: QuestionAnswerState | null | undefined,
  rawOptions?: unknown,
): EachAnswerSummaryView | null {
  if (!isEachAnswerState(state)) return null;
  const optionLabels = extractOptionLabels(rawOptions);
  return {
    settled: state.settled === true,
    answeredCount: Number(state.answered_count) || 0,
    expectedCount: Number(state.expected_count) || 0,
    answers: (state.answers || []).map((entry) => toAnswerEntryView(entry, optionLabels)),
    missing: (state.missing || []).map(toPersonView),
    left: (state.left || []).map(toPersonView),
    closed: (state.closed || []).map(toPersonView),
  };
}

export function eachChosenOptionIndices(state: QuestionAnswerState | null | undefined): Set<number> | null {
  if (!isEachAnswerState(state)) return null;
  const chosen = new Set<number>();
  for (const entry of state.answers || []) {
    for (const idx of entry.options || []) {
      if (Number.isInteger(idx) && idx >= 0) chosen.add(idx);
    }
  }
  return chosen;
}

export interface RereadableMessage {
  id?: number | null;
  kind?: string | null;
  reply_to?: number | null;
  request?: {
    answer_mode?: QuestionAnswerMode | null;
    answer_state?: QuestionAnswerState | null;
  } | null;
  event_data?: {
    request_id?: number | null;
    unblocked_questions?: number[] | null;
  } | null;
}

function isEachRequestMessage(m: RereadableMessage | null | undefined): boolean {
  if (!m || m.kind !== 'request' || !m.request) return false;
  return m.request.answer_mode === 'each' || m.request.answer_state?.mode === 'each';
}

export function questionIdsToReread(
  added: readonly RereadableMessage[] | null | undefined,
  msgsById: ReadonlyMap<number, RereadableMessage> | null | undefined,
): number[] {
  if (!added || !added.length || !msgsById) return [];
  const ids = new Set<number>();
  const maybeAdd = (id: unknown) => {
    if (typeof id !== 'number' || !Number.isInteger(id) || id <= 0) return;
    if (isEachRequestMessage(msgsById.get(id))) ids.add(id);
  };
  for (const m of added) {
    if (!m) continue;
    maybeAdd(m.reply_to);
    if (m.kind === 'system' && m.event_data) {
      maybeAdd(m.event_data.request_id);
      if (Array.isArray(m.event_data.unblocked_questions)) {
        for (const qid of m.event_data.unblocked_questions) maybeAdd(qid);
      }
    }
  }
  return [...ids];
}
