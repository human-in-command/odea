
import type { MachineRow } from './machine-connect-pure.ts';
import type { RepoIn, RootIn } from './machines-repos-pure.ts';
import type { Consent, ConsentRequest } from './launch-consent-pure.ts';
import type { PermissionDeclaration } from './machines-tool-version-pure.ts';
import type { RawMCP } from './machines-mcp-pure.ts';
import type { Apiv3MachineScopes, Apiv3ToolUpdateProgress } from '../../../tests/front/types/api.generated.js';

export type { MachineRow, RepoIn, RootIn };

export type ConnectorIn = {
  version?: string | null,
  fingerprint?: string | null,
  declared_at?: string | null,
  seen_at?: string | null,
  alive?: boolean,
};
export type SystemIn = {
  os?: string,
  version?: string | null,
  arch?: string | null,
  kernel?: string | null,
  wsl?: boolean,
  source?: string | null,
  measured_at?: string | null,
};
export type ToolIn = {
  tool?: string,
  version?: string | null,
  state?: string,
  installed?: boolean | null,
  deprecated?: boolean,
  tool_account_id?: string | number | null,
  credential_missing?: boolean,
  launch_consent?: Consent | null,
  declaration?: PermissionDeclaration | null,
  consent_request?: ConsentRequest | null,
  capabilities?: Record<string, CapabilityIn> | null,
  mcp?: RawMCP | null,
  compat_status?: string | null,
  tested_min_version?: string | null,
  tested_max_version?: string | null,
  available_version?: string | null,
  available_compat_status?: string | null,
  version_major?: string | null,
  major_confirmed_by?: string | null,
  major_confirmed_at?: string | null,
  update?: Apiv3ToolUpdateProgress | null,
  decided_by?: string | null,
  decided_at?: string | null,
};
export type CapabilityIn = {
  state?: string,
  via?: string | null,
  reason_code?: string | null,
  reason?: string | null,
};
export type InvMachine = MachineRow & {
  id?: string | number,
  connector?: ConnectorIn | null,
  system?: SystemIn | null,
  capabilities?: Record<string, CapabilityIn> | null,
  installations?: ToolIn[] | null,
  inventory?: {tools?: ToolIn[] | null, roots?: RootIn[] | null} | null,
  repositories?: RepoIn[] | null,
  owner?: string,
  unread?: string[] | null,
  tool_accounts?: Array<string | number> | null,
  scopes?: Apiv3MachineScopes,
  linger?: 'active' | 'inactive' | 'not_applicable',
};

export {};
