import { vi } from 'vitest';
import type { Passkey } from '@/features/settings/api';

/**
 * Fake WebAuthn API for jsdom tests (none exists by default). `create` and
 * `get` resolve to credentials whose toJSON() returns the given JSON, which
 * is what the app posts to the API.
 */
export function installFakeWebAuthn(
  options: {
    create?: () => Promise<Credential | null>;
    get?: () => Promise<Credential | null>;
    conditional?: boolean;
  } = {},
) {
  const createImpl = options.create ?? (() => Promise.resolve(null));
  const getImpl = options.get ?? (() => Promise.resolve(null));
  const create = vi.fn<(request?: CredentialCreationOptions) => Promise<Credential | null>>(() =>
    createImpl(),
  );
  const get = vi.fn<(request?: CredentialRequestOptions) => Promise<Credential | null>>(() =>
    getImpl(),
  );
  // A constructor function, like the browser's PublicKeyCredential.
  const FakePublicKeyCredential = Object.assign(
    function PublicKeyCredential() {
      // Never constructed by the app; only its static members are read.
    },
    {
      isConditionalMediationAvailable: () => Promise.resolve(options.conditional ?? false),
    },
  );
  Object.defineProperty(window, 'PublicKeyCredential', {
    value: FakePublicKeyCredential,
    configurable: true,
    writable: true,
  });
  Object.defineProperty(navigator, 'credentials', {
    value: { create, get },
    configurable: true,
    writable: true,
  });
  return { create, get };
}

export function uninstallFakeWebAuthn() {
  Reflect.deleteProperty(window, 'PublicKeyCredential');
  Reflect.deleteProperty(navigator, 'credentials');
}

/** A credential object as the browser would return it (JSON form via toJSON). */
export function fakeCredential(json: Record<string, unknown>): Credential {
  return {
    id: typeof json.id === 'string' ? json.id : 'cred-1',
    type: 'public-key',
    toJSON: () => json,
  } as unknown as Credential;
}

export const CREATION_OPTIONS = {
  rp: { id: 'localhost', name: 'Montra' },
  user: { id: 'AQID', name: 'asha@example.com', displayName: 'Asha Rao' },
  challenge: 'BAUG',
  pubKeyCredParams: [{ type: 'public-key', alg: -7 }],
};

export const REQUEST_OPTIONS = { challenge: 'BAUG', rpId: 'localhost' };

export function makePasskey(overrides: Partial<Passkey> = {}): Passkey {
  return {
    id: '5d1e2c3b-4a59-4687-9a0b-1c2d3e4f5a6b',
    nickname: 'Work laptop',
    transports: ['internal'],
    backup_eligible: true,
    created_at: '2026-11-01T09:00:00Z',
    last_used_at: '2026-11-04T09:55:00Z',
    ...overrides,
  };
}
