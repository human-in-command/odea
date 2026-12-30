
import { tn, tp } from '../i18n/i18n-pure.ts';

export type DocLine = Record<string, unknown>;
export type DeckReader = import('../../../tests/front/types/api.generated.js').Apiv3DeckReaderSummary;
export type DocSign = { label: string, classe: string, aide: string };
export type DeckStanding = { section: 'pending' | 'sent' | 'filed', sign: DocSign };

export function recordOf(v: unknown): DocLine | null {
  return v && typeof v === 'object' ? (v as DocLine) : null;
}

function strOrNull(v: unknown): string | null {
  return v ? String(v) : null;
}

export function presentLines(list: unknown[] | null | undefined): DocLine[] {
  const out: DocLine[] = [];
  for (const v of list || []) {
    const l = recordOf(v);
    if (l) out.push(l);
  }
  return out;
}

export function readKind(_v: unknown): 'document' {
  return 'document';
}

export const WORDS = {
  document: {
    get noun() { return tp('docs.kind_document'); }, get Noun() { return tp('docs.w_doc_Nom'); },
    get le() { return tp('docs.w_doc_le'); }, get Le() { return tp('docs.w_doc_Le'); },
    get ce() { return tp('docs.w_doc_ce'); }, get Ce() { return tp('docs.w_doc_Ce'); },
    get du() { return tp('docs.w_doc_du'); }, get au() { return tp('docs.w_doc_au'); },
    get un() { return tp('docs.w_doc_un'); },
  },
};

export function wordsOf(_x: unknown) { return WORDS.document; }

export function attachmentKind(type: string | null | undefined) {
  if (type === 'application/pdf') return 'pdf';
  if (type === 'application/zip') return 'zip';
  if (type === 'application/octet-stream') return 'fichier';
  if (type === 'video/mp4' || type === 'video/webm') return 'video';
  if (/^audio\/(mpeg|wav|mp4|ogg|flac)$/.test(type || '')) return 'audio';
  if (type === 'text/plain') return 'texte';
  return /^image\/(png|jpeg|gif|webp)$/.test(type || '') ? 'image' : null;
}

export function lineNature(line: DocLine | null | undefined): 'read' | 'decide' {
  if (line && (line.nature === 'read' || line.nature === 'decide')) return line.nature;
  return line && line.genre === 'travail' ? 'decide' : 'read';
}

export function readerOf(line: DocLine | null | undefined): DeckReader | null {
  return ((recordOf(line && line.reader) as unknown) as DeckReader | null);
}

export function isInPreparationReader(line: DocLine | null | undefined): boolean {
  return readerOf(line)?.state === 'in_preparation';
}

function signOf(label: string, cssClass: string, tip: string): DocSign {
  return { label, classe: cssClass, aide: tip };
}

function said(key: string, cssClass: string, tip: string) {
  return signOf(tp(key), cssClass, tp(tip, { nom: tp('docs.kind_document') }));
}

function saidLeft(left: number) {
  return signOf(tp('docs.sign_n', { n: left }), 'trancher', tn('docs.sign_n_tip', left, { nom: tp('docs.kind_document') }));
}

const FILED_WORDS: Record<string, [string, string]> = {
  read: ['docs.state_lu', 'lu'],
  unopened: ['docs.filed_unread', 'range'],
  decided: ['docs.sign_tranche', 'tranche'],
  automatic: ['docs.filed_auto', 'range'],
};

function filedStanding(key: string, cssClass: string): DeckStanding {
  const label = tp(key);
  return { section: 'filed', sign: signOf(label, cssClass, tp('dt.tip_filed', { nom: tp('docs.kind_document'), libelle: label })) };
}

export function deckStanding(line: DocLine | null | undefined): DeckStanding | null {
  const reader = readerOf(line);
  if (!line || !reader) return null;
  if (isInPreparationReader(line)) {
    return { section: 'pending', sign: signOf('', 'prep', tp('dt.tip_in_preparation')) };
  }
  if (reader.answered || reader.state === 'answered') {
    return { section: reader.state === 'filed' ? 'filed' : 'sent', sign: said('docs.sign_sent', 'tranche', 'docs.sign_sent_tip') };
  }
  if (reader.state === 'filed') {
    const state = lineState(line);
    return filedStanding(...(FILED_WORDS[String(state && state.comment)] || (['docs.state_range', 'range'] as [string, string])));
  }
  if (reader.state === 'to_answer') {
    if (!reader.remaining) return { section: 'pending', sign: said('docs.sign_to_send', 'trancher', 'docs.sign_to_send_tip') };
    return { section: 'pending', sign: saidLeft(reader.remaining) };
  }
  if (lineNature(line) === 'decide' && line.deck_state === 'reviewed') return filedStanding('docs.state_range', 'range');
  return { section: 'pending', sign: said('docs.sign_lire', 'lire', 'docs.sign_lire_tip') };
}

export function isFiledLine(line: DocLine | null | undefined): boolean {
  return deckStanding(line)?.section === 'filed';
}

/** The sign of the server's state; a line the server could not read says only what its nature asks. */
export function documentSign(natureKind: string | null | undefined, line: DocLine | null | undefined): DocSign {
  const standing = deckStanding(line);
  if (standing) return standing.sign;
  return natureKind === 'decide' ? said('docs.sign_trancher', 'trancher', 'docs.sign_trancher_tip')
    : said('docs.sign_lire', 'lire', 'docs.sign_lire_tip');
}

const WHATS_NEW = [
  ['added', 'docs.new_added'],
  ['modified', 'docs.new_edited'],
  ['remarks', 'docs.remarks'],
  ['replies', 'docs.new_replies'],
];

// Empty string means no changes; drives the "modified" badge.
export function whatsNewLabel(n: unknown): string {
  if (!n || typeof n !== 'object') return '';
  const shares = [];
  for (const [key, k] of WHATS_NEW) {
    const v = Math.trunc(Number(Reflect.get(n, key)));
    if (!v || v < 0) continue;
    shares.push(tn(k, v));
  }
  return shares.join(', ');
}

function lineSignOf(line: DocLine | null | undefined) {
  return documentSign(lineNature(line), line);
}

export function sign(line: DocLine): string { return lineSignOf(line).label; }

export function lineHelp(line: DocLine): string { return `${line.title} — ${lineSignOf(line).aide}`; }

export function signClass(line: DocLine): string { return lineSignOf(line).classe; }

// Older servers omit nature; genre only exists on card lines.
export function isReading(x: DocLine | null | undefined): boolean {
  if (!x) return false;
  if (x.nature === 'read') return true;
  if (x.nature === 'decide') return false;
  return x.genre === 'texte';
}

export function finishedLabel(): string { return tp('docs.done_btn'); }

export function doneHelp(): string { return tp('docs.done_tip'); }

// Top-level state wins over thread-human human_state.
export function lineState(l: DocLine | null | undefined): { state: string, comment: string | null, filed_at: string | null } | null {
  if (!l) return null;
  if (l.state) return { state: String(l.state), comment: strOrNull(l.comment), filed_at: strOrNull(l.filed_at) };
  const e = recordOf(l.human_state);
  if (e && e.state) return { state: String(e.state), comment: strOrNull(e.comment), filed_at: strOrNull(e.filed_at) };
  return null;
}

export function isNote(x: DocLine | null | undefined): boolean { return !!x && x.audience === 'agents' && x.nature !== 'decide'; }

export function isNew(l: DocLine | null | undefined): boolean {
  return !!readerOf(l)?.unread;
}

export function openingRef(documentId: unknown, deckId: unknown): string | null {
  const t = Number(deckId);
  if (Number.isInteger(t) && t > 0) return `t${t}`;
  const d = Number(documentId);
  if (Number.isInteger(d) && d > 0) return `d${d}`;
  return null;
}

// Older servers send both lists until decks carry nature.
export function listFromDeck(decks: Array<DocLine | null | undefined> | null | undefined): boolean {
  return (decks || []).some((d) => d && (d.nature === 'read' || d.nature === 'decide'));
}
