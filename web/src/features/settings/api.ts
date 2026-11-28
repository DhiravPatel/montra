import { api } from '@/shared/api/client';
import { apiData } from '@/shared/api/request';
import type { components } from '@/shared/api/schema';
import type { Session } from '@/shared/api/types';
import type { PasskeyCredentialJSON } from '@/shared/auth/webauthn';

type Schemas = components['schemas'];
export type Passkey = Schemas['PasskeyDTO'];
export type LinkedIdentity = Schemas['IdentityDTO'];

export const sessionsQueryKey = ['me', 'sessions'] as const;
export const passkeysQueryKey = ['me', 'passkeys'] as const;
export const identitiesQueryKey = ['me', 'identities'] as const;

/** Account-security endpoints (session required). */
export const securityApi = {
  // List data is never null (empty lists are `[]`).
  listSessions: (signal?: AbortSignal): Promise<Session[]> =>
    apiData(api.GET('/me/sessions', signal ? { signal } : {})),
  revokeSession: (sessionId: string) =>
    apiData(api.DELETE('/me/sessions/{sessionId}', { params: { path: { sessionId } } })),
  changePassword: (currentPassword: string, newPassword: string) =>
    apiData(
      api.POST('/me/password', {
        body: { current_password: currentPassword, new_password: newPassword },
      }),
    ),
  startTotpSetup: () => apiData(api.POST('/me/mfa/totp/setup')),
  activateTotp: (code: string) => apiData(api.POST('/me/mfa/totp/activate', { body: { code } })),
  disableTotp: (proof: { code: string } | { recovery_code: string }) =>
    apiData(api.POST('/me/mfa/totp/disable', { body: proof })),
  regenerateRecoveryCodes: () => apiData(api.POST('/me/mfa/recovery-codes')),
  // Passkeys (AUTH-014).
  listPasskeys: (signal?: AbortSignal): Promise<Passkey[]> =>
    apiData(api.GET('/me/passkeys', signal ? { signal } : {})),
  passkeyRegistrationOptions: () => apiData(api.POST('/me/passkeys/registration-options')),
  registerPasskey: (challengeId: string, credential: PasskeyCredentialJSON, nickname: string) =>
    apiData(
      api.POST('/me/passkeys', { body: { challenge_id: challengeId, credential, nickname } }),
    ),
  renamePasskey: (id: string, nickname: string) =>
    apiData(api.PATCH('/me/passkeys/{id}', { params: { path: { id } }, body: { nickname } })),
  deletePasskey: (id: string) =>
    apiData(api.DELETE('/me/passkeys/{id}', { params: { path: { id } } })),
  // Linked sign-in identities (Google).
  listIdentities: (signal?: AbortSignal): Promise<LinkedIdentity[]> =>
    apiData(api.GET('/me/identities', signal ? { signal } : {})),
  googleLinkStart: () => apiData(api.POST('/me/identities/google/start')),
  unlinkIdentity: (provider: 'google') =>
    apiData(api.DELETE('/me/identities/{provider}', { params: { path: { provider } } })),
};

/** Current device first, then most recently active. */
export function sortSessions(sessions: readonly Session[]): Session[] {
  return [...sessions].sort((a, b) => {
    if (a.current !== b.current) return a.current ? -1 : 1;
    return Date.parse(b.last_seen_at) - Date.parse(a.last_seen_at);
  });
}
