type DiffAuthor = {
  handle?: string|null;
  name?: string|null;
  display_name?: string|null;
  session_id?: number|null;
  session_code?: string|null;
  session_role?: string|null;
  repo?: string|null;
  machine?: string|null;
  model?: string|null;
  effort?: string|null;
  level?: string|null;
  ref?: string|null;
  agent_type?: string|null;
  external?: boolean|null;
};
type DiffMessage = {
  id?: number|string|null;
  thread_id?: number|null;
  kind?: string|null;
  content?: string|null;
  summary?: string|null;
  deleted?: boolean|null;
  deleted_at?: string|null;
  deleted_by?: string|null;
  deleted_reason?: string|null;
  hidden?: boolean|null;
  hidden_at?: string|null;
  hidden_by?: string|null;
  removed_at?: string|null;
  removal_reason?: string|null;
  reply_to?: number|string|null;
  reply_to_file?: unknown;
  viewed_doc?: number|null;
  viewed_doc_title?: string|null;
  created_at?: string|null;
  stakes?: string|null;
  confidences?: unknown;
  recommended?: number|null;
  options?: unknown;
  request?: unknown;
  for?: unknown;
  external?: unknown;
  author?: DiffAuthor|null;
  attachment?: unknown;
  files?: unknown;
  evidence?: unknown;
  secret?: unknown;
  secret_like?: unknown;
  _local?: boolean|null;
  _localState?: string|null;
};
type DeliveryState = {
  lu?: boolean|null;
  remis?: boolean|null;
  busy?: boolean|null;
};

function rotl32(x: number, r: number): number {
  return ((x << r) | (x >>> (32 - r))) >>> 0;
}

function fmix32(h: number): number {
  h ^= h >>> 16;
  h = Math.imul(h, 0x85ebca6b) >>> 0;
  h ^= h >>> 13;
  h = Math.imul(h, 0xc2b2ae35) >>> 0;
  h ^= h >>> 16;
  return h >>> 0;
}

function hex32(n: number): string {
  return (n >>> 0).toString(16).padStart(8, '0');
}

function fingerprint128(s: string): string {
  const c1 = 0x239b961b;
  const c2 = 0xab0e9789;
  const c3 = 0x38b34ae5;
  const c4 = 0xa1e38b93;
  let h1 = 0x9e3779b9;
  let h2 = 0x85ebca6b;
  let h3 = 0xc2b2ae35;
  let h4 = 0x27d4eb2f;
  const len = s.length;
  const nblocks = len >>> 3;
  for (let b = 0; b < nblocks; b++) {
    const off = b << 3;
    let k1 = (s.charCodeAt(off) | (s.charCodeAt(off + 1) << 16)) >>> 0;
    let k2 = (s.charCodeAt(off + 2) | (s.charCodeAt(off + 3) << 16)) >>> 0;
    let k3 = (s.charCodeAt(off + 4) | (s.charCodeAt(off + 5) << 16)) >>> 0;
    let k4 = (s.charCodeAt(off + 6) | (s.charCodeAt(off + 7) << 16)) >>> 0;

    k1 = Math.imul(k1, c1) >>> 0; k1 = rotl32(k1, 15); k1 = Math.imul(k1, c2) >>> 0; h1 ^= k1;
    h1 = rotl32(h1, 19); h1 = (h1 + h2) >>> 0; h1 = (Math.imul(h1, 5) + 0x561ccd1b) >>> 0;

    k2 = Math.imul(k2, c2) >>> 0; k2 = rotl32(k2, 16); k2 = Math.imul(k2, c3) >>> 0; h2 ^= k2;
    h2 = rotl32(h2, 17); h2 = (h2 + h3) >>> 0; h2 = (Math.imul(h2, 5) + 0x0bcaa747) >>> 0;

    k3 = Math.imul(k3, c3) >>> 0; k3 = rotl32(k3, 17); k3 = Math.imul(k3, c4) >>> 0; h3 ^= k3;
    h3 = rotl32(h3, 15); h3 = (h3 + h4) >>> 0; h3 = (Math.imul(h3, 5) + 0x96cd1c35) >>> 0;

    k4 = Math.imul(k4, c4) >>> 0; k4 = rotl32(k4, 18); k4 = Math.imul(k4, c1) >>> 0; h4 ^= k4;
    h4 = rotl32(h4, 13); h4 = (h4 + h1) >>> 0; h4 = (Math.imul(h4, 5) + 0x32ac3b17) >>> 0;
  }

  const tail = nblocks << 3;
  const rem = len & 7;
  let k1 = 0, k2 = 0, k3 = 0, k4 = 0;
  if (rem >= 7) k4 ^= s.charCodeAt(tail + 6);
  if (rem >= 6) k3 ^= s.charCodeAt(tail + 5) << 16;
  if (rem >= 5) k3 ^= s.charCodeAt(tail + 4);
  if (rem >= 4) k2 ^= s.charCodeAt(tail + 3) << 16;
  if (rem >= 3) k2 ^= s.charCodeAt(tail + 2);
  if (rem >= 2) k1 ^= s.charCodeAt(tail + 1) << 16;
  if (rem >= 1) k1 ^= s.charCodeAt(tail);
  if (rem > 6) { k4 = Math.imul(k4 >>> 0, c4) >>> 0; k4 = rotl32(k4, 18); k4 = Math.imul(k4, c1) >>> 0; h4 ^= k4; }
  if (rem > 4) { k3 = Math.imul(k3 >>> 0, c3) >>> 0; k3 = rotl32(k3, 17); k3 = Math.imul(k3, c4) >>> 0; h3 ^= k3; }
  if (rem > 2) { k2 = Math.imul(k2 >>> 0, c2) >>> 0; k2 = rotl32(k2, 16); k2 = Math.imul(k2, c3) >>> 0; h2 ^= k2; }
  if (rem > 0) { k1 = Math.imul(k1 >>> 0, c1) >>> 0; k1 = rotl32(k1, 15); k1 = Math.imul(k1, c2) >>> 0; h1 ^= k1; }

  const byteLen = (len << 1) >>> 0;
  h1 = (h1 ^ byteLen) >>> 0; h2 = (h2 ^ byteLen) >>> 0; h3 = (h3 ^ byteLen) >>> 0; h4 = (h4 ^ byteLen) >>> 0;
  h1 = (h1 + h2) >>> 0; h1 = (h1 + h3) >>> 0; h1 = (h1 + h4) >>> 0;
  h2 = (h2 + h1) >>> 0; h3 = (h3 + h1) >>> 0; h4 = (h4 + h1) >>> 0;
  h1 = fmix32(h1); h2 = fmix32(h2); h3 = fmix32(h3); h4 = fmix32(h4);
  h1 = (h1 + h2) >>> 0; h1 = (h1 + h3) >>> 0; h1 = (h1 + h4) >>> 0;
  h2 = (h2 + h1) >>> 0; h3 = (h3 + h1) >>> 0; h4 = (h4 + h1) >>> 0;
  return `${len.toString(16)}:${hex32(h1)}${hex32(h2)}${hex32(h3)}${hex32(h4)}`;
}

export function messageRenderSig(m: DiffMessage | null | undefined): string {
  if (!m || typeof m !== 'object') return '';
  const a = m.author;
  return fingerprint128(JSON.stringify([
    m.id ?? null,
    m.thread_id ?? null,
    m.kind ?? null,
    m.content ?? null,
    m.summary ?? null,
    !!m.deleted,
    m.deleted_at ?? null,
    m.deleted_by ?? null,
    m.deleted_reason ?? null,
    !!m.hidden,
    m.hidden_at ?? null,
    m.hidden_by ?? null,
    m.removed_at ?? null,
    m.removal_reason ?? null,
    m.reply_to ?? null,
    m.reply_to_file ?? null,
    m.viewed_doc ?? null,
    m.viewed_doc_title ?? null,
    m.created_at ?? null,
    m.stakes ?? null,
    m.confidences ?? null,
    m.recommended ?? null,
    m.options ?? null,
    m.request ?? null,
    m.for ?? null,
    m.external ?? null,
    a ? [a.handle ?? null, a.name ?? null, a.display_name ?? null, a.session_id ?? null,
      a.session_code ?? null, a.session_role ?? null, a.repo ?? null, a.machine ?? null,
      a.model ?? null, a.effort ?? null, a.level ?? null, a.ref ?? null,
      a.agent_type ?? null, !!a.external] : null,
    m.attachment ?? null,
    m.files ?? null,
    m.evidence ?? null,
    m.secret ?? null,
    m.secret_like ?? null,
    !!m._local,
    m._localState ?? null,
  ]));
}

export function shouldRebuildMessage(prev: DiffMessage | string | null | undefined, next: DiffMessage | null | undefined, hasDomNode: boolean): boolean {
  if (!hasDomNode || !prev || !next) return true;
  const prevSig = typeof prev === 'string' ? prev : messageRenderSig(prev);
  return !prevSig || prevSig !== messageRenderSig(next);
}

export function deliverySig(d: DeliveryState | null | undefined): string {
  if (!d || typeof d !== 'object') return '';
  return `${d.lu ? 1 : 0}|${d.remis ? 1 : 0}|${d.busy ? 1 : 0}`;
}

export function shouldReplaceDelivery(prev: DeliveryState | null | undefined, next: DeliveryState | null | undefined, hasDomNode: boolean): boolean {
  if (!next || typeof next !== 'object') return false;
  if (!hasDomNode || !prev) return true;
  return deliverySig(prev) !== deliverySig(next);
}
