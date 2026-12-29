import { currentAppLanguage } from '../i18n/i18n-pure.ts';

export type AdmEncryption = import('../../../tests/front/types/api.generated.js').AuthAdminConsoleEncryptionJSON;
export type AdmFormerKey = import('../../../tests/front/types/api.generated.js').AuthAdminConsoleFormerKeyJSON;
export type AdmEncryptionMode = import('../../../tests/front/types/api.generated.js').DomainContentEncryptionMode;
export type AdmEncryptionTarget = import('../../../tests/front/types/api.generated.js').DomainContentReencryptTarget;
export type AdmKeyState = import('../../../tests/front/types/api.generated.js').DomainContentKeyState;
export type AdmProgressState = import('../../../tests/front/types/api.generated.js').DomainContentEncryptionProgressState;
export type AdmFormerKeyRemoval = import('../../../tests/front/types/api.generated.js').DomainFormerKeyRemovalState;

const ENCRYPTION_LABELS: Record<string, Record<string, string>> = {
  en: {
    'enc.title': 'Content encryption',
    'enc.unavailable': 'Content encryption status is unavailable.',
    'enc.card_state': 'Status',
    'enc.card_key': 'Active key',
    'enc.card_plain': 'Plain remaining',
    'enc.card_old_key': 'Old key remaining',
    'enc.card_active': 'On active key',
    'enc.card_former': 'Former keys',
    'enc.card_downgrade': 'Downgrade',
    'enc.state_plain': 'Plain text',
    'enc.state_encrypted': 'Encrypted',
    'enc.state_encrypting': 'Encrypting',
    'enc.state_rotating': 'Rotating keys',
    'enc.state_decrypting': 'Decrypting',
    'enc.state_unknown_key': 'Missing key',
    'enc.key_lasting': '{id} (lasting)',
    'enc.key_ephemeral': '{id} (ephemeral)',
    'enc.counts': '{rows} rows · {attachments} files',
    'enc.former_none': 'None configured',
    'enc.former_safe': 'Safe to remove',
    'enc.former_keep': 'Keep in config',
    'enc.downgrade_ready': 'Ready',
    'enc.downgrade_pending': '{rows} rows · {attachments} files left',
    'enc.unknown_alert': '{count} item(s) use key(s) not configured on this server: {ids}. Keep or restore those keys before removing former keys.',
    'enc.decrypt_hint': 'Encrypted content remains while encryption is off. Set ODEA_CONTENT_ENCRYPTION=off explicitly (or run odea-server reencrypt) to return to plain text before downgrading.',
    'enc.former_table_title': 'Configured former keys',
    'enc.col_key_id': 'Key ID',
    'enc.col_rows': 'Rows',
    'enc.col_attachments': 'Files',
    'enc.col_removal': 'Status',
    'enc.key_safe': 'Safe to remove',
    'enc.key_in_use': 'Still in use',
    'enc.none': '—',
  },
  fr: {
    'enc.title': 'Chiffrement du contenu',
    'enc.unavailable': 'L’état du chiffrement est indisponible.',
    'enc.card_state': 'État',
    'enc.card_key': 'Clé active',
    'enc.card_plain': 'En clair restant',
    'enc.card_old_key': 'Ancienne clé restante',
    'enc.card_active': 'Sur la clé active',
    'enc.card_former': 'Anciennes clés',
    'enc.card_downgrade': 'Retour arrière',
    'enc.state_plain': 'En clair',
    'enc.state_encrypted': 'Chiffré',
    'enc.state_encrypting': 'Chiffrement en cours',
    'enc.state_rotating': 'Rotation des clés',
    'enc.state_decrypting': 'Déchiffrement en cours',
    'enc.state_unknown_key': 'Clé manquante',
    'enc.key_lasting': '{id} (durable)',
    'enc.key_ephemeral': '{id} (éphémère)',
    'enc.counts': '{rows} lignes · {attachments} fichiers',
    'enc.former_none': 'Aucune configurée',
    'enc.former_safe': 'Retrait sûr',
    'enc.former_keep': 'À conserver',
    'enc.downgrade_ready': 'Prêt',
    'enc.downgrade_pending': '{rows} lignes · {attachments} fichiers restants',
    'enc.unknown_alert': '{count} élément(s) utilisent des clés absentes de ce serveur : {ids}. Conservez ou restaurez ces clés avant de retirer les anciennes.',
    'enc.decrypt_hint': 'Du contenu chiffré reste présent alors que le chiffrement est désactivé. Définissez explicitement ODEA_CONTENT_ENCRYPTION=off (ou lancez odea-server reencrypt) pour revenir en clair avant un retour arrière.',
    'enc.former_table_title': 'Anciennes clés configurées',
    'enc.col_key_id': 'Identifiant',
    'enc.col_rows': 'Lignes',
    'enc.col_attachments': 'Fichiers',
    'enc.col_removal': 'Statut',
    'enc.key_safe': 'Retrait sûr',
    'enc.key_in_use': 'Encore utilisée',
    'enc.none': '—',
  },
};

export const ENCRYPTION_LABEL_KEYS: readonly string[] = Object.keys(ENCRYPTION_LABELS.en);

function encryptionLang(): 'en' | 'fr' {
  return currentAppLanguage() === 'en' ? 'en' : 'fr';
}

export function encryptionT(key: string, vars?: Record<string, string | number> | null): string {
  const lang = encryptionLang();
  let txt = (ENCRYPTION_LABELS[lang] && ENCRYPTION_LABELS[lang][key]) ?? ENCRYPTION_LABELS.fr[key] ?? key;
  if (vars) {
    for (const [name, val] of Object.entries(vars)) txt = txt.replaceAll(`{${name}}`, String(val));
  }
  return txt;
}

const VALID_MODES = new Set<AdmEncryptionMode>(['off', 'on']);
const VALID_TARGETS = new Set<AdmEncryptionTarget>(['encrypt', 'plain', 'secrets']);
const VALID_KEY_STATES = new Set<AdmKeyState>(['ephemeral', 'lasting']);
const VALID_STATES = new Set<AdmProgressState>(['plain', 'encrypted', 'encrypting', 'rotating', 'decrypting', 'unknown_key']);
const VALID_REMOVALS = new Set<AdmFormerKeyRemoval>(['none', 'safe', 'keep']);

function nonNegInt(raw: unknown): number {
  const num = Number(raw);
  if (!Number.isFinite(num) || num < 0) return 0;
  return Math.floor(num);
}

function pickClosed<T extends string>(raw: unknown, allowed: Set<T>, fallback: T): T {
  const val = typeof raw === 'string' ? raw.trim() : '';
  return allowed.has(val as T) ? (val as T) : fallback;
}

function sanitizeFormerKey(raw: unknown): AdmFormerKey | null {
  if (!raw || typeof raw !== 'object') return null;
  const item = raw as Record<string, unknown>;
  const keyID = typeof item.key_id === 'string' ? item.key_id.trim() : '';
  if (!keyID) return null;
  return {
    key_id: keyID,
    remaining_rows: nonNegInt(item.remaining_rows),
    remaining_attachments: nonNegInt(item.remaining_attachments),
    safe_to_remove: item.safe_to_remove === true,
  };
}

export function sanitizeEncryption(raw: unknown): AdmEncryption | null {
  if (!raw || typeof raw !== 'object') return null;
  const src = raw as Record<string, unknown>;
  if (typeof src.mode !== 'string' || !VALID_MODES.has(src.mode.trim() as AdmEncryptionMode)) return null;
  const unknownKeyIDs = Array.isArray(src.unknown_key_ids)
    ? src.unknown_key_ids
      .filter((entry): entry is string => typeof entry === 'string')
      .map((entry) => entry.trim())
      .filter(Boolean)
    : [];
  const formerKeys = Array.isArray(src.former_keys)
    ? src.former_keys.map(sanitizeFormerKey).filter((entry): entry is AdmFormerKey => entry !== null)
    : [];
  return {
    mode: pickClosed(src.mode, VALID_MODES, 'off'),
    target: pickClosed(src.target, VALID_TARGETS, 'secrets'),
    key_state: pickClosed(src.key_state, VALID_KEY_STATES, 'ephemeral'),
    active_key_id: typeof src.active_key_id === 'string' ? src.active_key_id.trim() : '',
    state: pickClosed(src.state, VALID_STATES, 'plain'),
    plain_rows: nonNegInt(src.plain_rows),
    plain_attachments: nonNegInt(src.plain_attachments),
    active_key_rows: nonNegInt(src.active_key_rows),
    active_key_attachments: nonNegInt(src.active_key_attachments),
    old_key_rows: nonNegInt(src.old_key_rows),
    old_key_attachments: nonNegInt(src.old_key_attachments),
    encrypted_content_rows: nonNegInt(src.encrypted_content_rows),
    encrypted_content_attachments: nonNegInt(src.encrypted_content_attachments),
    unknown_key_items: nonNegInt(src.unknown_key_items),
    unknown_key_ids: unknownKeyIDs,
    former_keys: formerKeys,
    former_key_removal: pickClosed(src.former_key_removal, VALID_REMOVALS, 'none'),
    can_remove_former_keys: src.can_remove_former_keys === true,
    ready_for_downgrade: src.ready_for_downgrade === true,
  };
}

export type EncryptionCard = {
  key: string;
  label: string;
  value: string;
  tone: string;
};

export type EncryptionFormerKeyView = {
  keyID: string;
  remainingRows: number;
  remainingAttachments: number;
  statusLabel: string;
  statusTone: string;
};

export type EncryptionCardModel = {
  available: boolean;
  cards: EncryptionCard[];
  unknownAlert: string | null;
  decryptHint: string | null;
  formerKeys: EncryptionFormerKeyView[];
};

function stateTone(state: AdmProgressState): string {
  if (state === 'encrypted') return 'ok';
  if (state === 'unknown_key') return 'bad';
  if (state === 'encrypting' || state === 'rotating' || state === 'decrypting') return 'warn';
  return '';
}

function formerRemovalTone(removal: AdmFormerKeyRemoval): string {
  if (removal === 'safe') return 'ok';
  if (removal === 'keep') return 'warn';
  return '';
}

export function buildEncryptionCardModel(status: AdmEncryption | null | undefined): EncryptionCardModel {
  if (!status) {
    return { available: false, cards: [], unknownAlert: null, decryptHint: null, formerKeys: [] };
  }
  const activeKeyText = status.active_key_id
    ? encryptionT(status.key_state === 'lasting' ? 'enc.key_lasting' : 'enc.key_ephemeral', { id: status.active_key_id })
    : encryptionT('enc.none');
  const plainCount = status.plain_rows + status.plain_attachments;
  const oldKeyCount = status.old_key_rows + status.old_key_attachments;
  const formerList = status.former_keys || [];
  const unknownList = status.unknown_key_ids || [];

  const cards: EncryptionCard[] = [
    {
      key: 'state',
      label: encryptionT('enc.card_state'),
      value: encryptionT(`enc.state_${status.state}`),
      tone: stateTone(status.state),
    },
    {
      key: 'active_key',
      label: encryptionT('enc.card_key'),
      value: activeKeyText,
      tone: status.key_state === 'ephemeral' ? 'warn' : '',
    },
    {
      key: 'plain_remaining',
      label: encryptionT('enc.card_plain'),
      value: encryptionT('enc.counts', { rows: status.plain_rows, attachments: status.plain_attachments }),
      tone: status.mode === 'on' ? (plainCount > 0 ? 'warn' : 'ok') : '',
    },
    {
      key: 'old_key_remaining',
      label: encryptionT('enc.card_old_key'),
      value: encryptionT('enc.counts', { rows: status.old_key_rows, attachments: status.old_key_attachments }),
      tone: oldKeyCount > 0 ? 'warn' : (formerList.length > 0 ? 'ok' : ''),
    },
    {
      key: 'former_removal',
      label: encryptionT('enc.card_former'),
      value: encryptionT(`enc.former_${status.former_key_removal}`),
      tone: formerRemovalTone(status.former_key_removal),
    },
  ];

  if (status.mode === 'off') {
    cards.push({
      key: 'downgrade',
      label: encryptionT('enc.card_downgrade'),
      value: status.ready_for_downgrade
        ? encryptionT('enc.downgrade_ready')
        : encryptionT('enc.downgrade_pending', {
          rows: status.encrypted_content_rows,
          attachments: status.encrypted_content_attachments,
        }),
      tone: status.ready_for_downgrade ? 'ok' : 'warn',
    });
  } else {
    cards.push({
      key: 'active_encrypted',
      label: encryptionT('enc.card_active'),
      value: encryptionT('enc.counts', { rows: status.active_key_rows, attachments: status.active_key_attachments }),
      tone: '',
    });
  }

  const unknownAlert = status.unknown_key_items > 0
    ? encryptionT('enc.unknown_alert', {
      count: status.unknown_key_items,
      ids: unknownList.join(', ') || encryptionT('enc.none'),
    })
    : null;

  const decryptHint = status.mode === 'off' && !status.ready_for_downgrade && status.target !== 'plain'
    ? encryptionT('enc.decrypt_hint')
    : null;

  const formerKeys: EncryptionFormerKeyView[] = formerList.map((item) => ({
    keyID: item.key_id,
    remainingRows: item.remaining_rows,
    remainingAttachments: item.remaining_attachments,
    statusLabel: encryptionT(item.safe_to_remove ? 'enc.key_safe' : 'enc.key_in_use'),
    statusTone: item.safe_to_remove ? 'ok' : 'warn',
  }));

  return {
    available: true,
    cards,
    unknownAlert,
    decryptHint,
    formerKeys,
  };
}
