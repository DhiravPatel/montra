import { afterEach, describe, expect, it } from 'vitest';
import {
  createPasskey,
  decodeCreationOptions,
  decodeRequestOptions,
  encodeCredential,
  getPasskey,
  isConditionalMediationAvailable,
  isPasskeyError,
  isPasskeySupported,
} from './webauthn';

import { installFakeWebAuthn, uninstallFakeWebAuthn } from '@/tests/webauthn';

const bytes = (...values: number[]) => new Uint8Array(values).buffer;

describe('webauthn helpers', () => {
  afterEach(uninstallFakeWebAuthn);

  it('reports support only when the browser has PublicKeyCredential and navigator.credentials', async () => {
    expect(isPasskeySupported()).toBe(false);
    expect(await isConditionalMediationAvailable()).toBe(false);
    installFakeWebAuthn({ conditional: true });
    expect(isPasskeySupported()).toBe(true);
    expect(await isConditionalMediationAvailable()).toBe(true);
  });

  it('decodes base64url options into ArrayBuffers (challenge, user id, credential lists)', () => {
    const creation = decodeCreationOptions({
      rp: { id: 'localhost', name: 'Montra' },
      user: { id: 'AQID', name: 'asha@example.com', displayName: 'Asha' },
      challenge: 'BAUG',
      pubKeyCredParams: [{ type: 'public-key', alg: -7 }],
      excludeCredentials: [{ type: 'public-key', id: 'BwgJ', transports: ['internal'] }],
    });
    expect(Array.from(new Uint8Array(creation.challenge as ArrayBuffer))).toEqual([4, 5, 6]);
    expect(Array.from(new Uint8Array(creation.user.id as ArrayBuffer))).toEqual([1, 2, 3]);
    expect(creation.excludeCredentials).toHaveLength(1);
    expect(Array.from(new Uint8Array(creation.excludeCredentials?.[0]?.id as ArrayBuffer))).toEqual(
      [7, 8, 9],
    );
    expect(creation.excludeCredentials?.[0]?.transports).toEqual(['internal']);
    expect(creation.rp.id).toBe('localhost');

    const request = decodeRequestOptions({ challenge: 'Cg', rpId: 'localhost' });
    expect(Array.from(new Uint8Array(request.challenge as ArrayBuffer))).toEqual([10]);
    expect(request.allowCredentials).toBeUndefined();
  });

  it('encodes a credential by hand when toJSON() is missing', () => {
    const credential = {
      id: 'AQID',
      rawId: bytes(1, 2, 3),
      type: 'public-key',
      authenticatorAttachment: 'platform',
      response: {
        clientDataJSON: bytes(123, 125),
        authenticatorData: bytes(0, 1),
        signature: bytes(255),
        userHandle: bytes(9),
      },
      getClientExtensionResults: () => ({}),
    } as unknown as Credential;
    expect(encodeCredential(credential)).toEqual({
      id: 'AQID',
      rawId: 'AQID',
      type: 'public-key',
      authenticatorAttachment: 'platform',
      response: {
        clientDataJSON: 'e30',
        authenticatorData: 'AAE',
        signature: '_w',
        userHandle: 'CQ',
      },
      clientExtensionResults: {},
    });
  });

  it('prefers toJSON() and classifies browser failures', async () => {
    const json = { id: 'x', rawId: 'x', type: 'public-key', response: {} };
    const { create, get } = installFakeWebAuthn({
      create: () => Promise.resolve({ toJSON: () => json } as unknown as Credential),
      get: () => Promise.reject(new DOMException('cancelled', 'NotAllowedError')),
    });
    await expect(createPasskey({ challenge: 'AA', user: { id: 'AA' } })).resolves.toEqual(json);
    expect(create).toHaveBeenCalledTimes(1);
    const failure = await getPasskey({ challenge: 'AA' }).catch((error: unknown) => error);
    expect(isPasskeyError(failure) && failure.reason).toBe('cancelled');
    expect(get).toHaveBeenCalledTimes(1);

    get.mockRejectedValueOnce(new DOMException('exists', 'InvalidStateError'));
    const exists = await getPasskey({ challenge: 'AA' }).catch((error: unknown) => error);
    expect(isPasskeyError(exists) && exists.reason).toBe('exists');

    uninstallFakeWebAuthn();
    const unsupported = await getPasskey({ challenge: 'AA' }).catch((error: unknown) => error);
    expect(isPasskeyError(unsupported) && unsupported.reason).toBe('unsupported');
  });
});
