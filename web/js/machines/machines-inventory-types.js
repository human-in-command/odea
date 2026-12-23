/*
 * Odea v2 — machines-inventory-types.js:
 * the shapes of a machine as the inventory and the Machines screen read it. Types only:
 * no code and no DOM import, so the pure modules can name a machine without loading the screen.
 *
 * Imported for its typedefs by machines-inventory.js (which re-exports them) and machines-board-pure.js.
 */

/** @typedef {import('./machine-connect-pure.js').MachineRow} MachineRow */
/** @typedef {import('./machines-repos-pure.js').RepoIn} RepoIn */
/** @typedef {import('./machines-repos-pure.js').RootIn} RootIn */

/**
 * The connector of a machine, as the directory serves it.
 * @typedef {object} ConnectorIn
 * @property {string | null} [version]
 * @property {string | null} [fingerprint]
 * @property {string | null} [declared_at]
 * @property {string | null} [seen_at]
 * @property {boolean} [alive]
 */
/**
 * The system of a machine: its family, version and measure.
 * @typedef {object} SystemIn
 * @property {string} [os]
 * @property {string | null} [version]
 * @property {string | null} [arch]
 * @property {string | null} [kernel]
 * @property {boolean} [wsl]
 * @property {string | null} [source]
 * @property {string | null} [measured_at]
 */
/**
 * A tool of a machine: an installation or an inventory line.
 * @typedef {object} ToolIn
 * @property {string} [tool]
 * @property {string | null} [version]
 * @property {string} [state]
 * @property {boolean} [deprecated]
 * @property {string | number | null} [tool_account_id]
 * @property {boolean} [credential_missing]
 * @property {import('./launch-consent-pure.js').Consent | null} [launch_consent]
 * @property {import('./launch-consent-pure.js').ConsentRequest | null} [consent_request]
 * @property {import('./machines-mcp-pure.js').RawMCP | null} [mcp]
 * @property {string | null} [compat_status]
 * @property {string | null} [tested_min_version]
 * @property {string | null} [tested_max_version]
 */
/**
 * What a machine can do, for one capability.
 * @typedef {object} CapabilityIn
 * @property {string} [state]
 * @property {string | null} [via]
 * @property {string | null} [reason_code]
 * @property {string | null} [reason]
 */
/**
 * A machine as the inventory reads it.
 * @typedef {MachineRow & {
 *   id?: string | number,
 *   connector?: ConnectorIn | null,
 *   system?: SystemIn | null,
 *   capabilities?: Record<string, CapabilityIn> | null,
 *   installations?: ToolIn[] | null,
 *   inventory?: {tools?: ToolIn[] | null, roots?: RootIn[] | null} | null,
 *   repositories?: RepoIn[] | null,
 *   owner?: string,
 *   unread?: string[] | null,
 *   tool_accounts?: Array<string | number> | null,
 *   scopes?: import('../../../tests/front/types/api.generated.js').Apiv3MachineScopes
 * }} InvMachine
 */

export {};
