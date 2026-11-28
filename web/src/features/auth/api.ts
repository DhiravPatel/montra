import { api } from '@/shared/api/client';
import { apiData } from '@/shared/api/request';
import type { components } from '@/shared/api/schema';
import type { PasskeyCredentialJSON, PasskeyOptionsJSON } from '@/shared/auth/webauthn';

type Schemas = components['schemas'];
export type RegisterRequest = Schemas['RegisterBody'];
export type MfaVerifyRequest = Schemas['MfaVerifyBody'];
export type GoogleStartRequest = Schemas['GoogleStartBody'];

/** Public authentication endpoints (no session required). */
export const authApi = {
  register: (body: RegisterRequest) => apiData(api.POST('/auth/register', { body })),
  login: (body: { email: string; password: string }) => apiData(api.POST('/auth/login', { body })),
  verifyMfa: (body: MfaVerifyRequest) => apiData(api.POST('/auth/mfa/verify', { body })),
  verifyEmail: (token: string) => apiData(api.POST('/auth/email/verify', { body: { token } })),
  resendVerification: (email: string) =>
    apiData(api.POST('/auth/email/resend', { body: { email } })),
  requestPasswordReset: (email: string) =>
    apiData(api.POST('/auth/password/forgot', { body: { email } })),
  resetPassword: (token: string, newPassword: string) =>
    apiData(api.POST('/auth/password/reset', { body: { token, new_password: newPassword } })),
  passkeyLogin: (challengeId: string, credential: PasskeyCredentialJSON) =>
    apiData(
      api.POST('/auth/passkey', {
        body: { challenge_id: challengeId, credential, device_name: '' },
      }),
    ),
  googleStart: (body: GoogleStartRequest) => apiData(api.POST('/auth/google/start', { body })),
  googleCallback: (code: string, state: string) =>
    apiData(api.POST('/auth/google/callback', { body: { code, state } })),
};

export type { PasskeyCredentialJSON, PasskeyOptionsJSON };
