import { api } from '@/shared/api/client';
import { apiData } from '@/shared/api/request';
import type { components } from '@/shared/api/schema';

/**
 * Thin wrapper over the native WebAuthn API (no library). The API returns
 * options in their JSON form (binary fields base64url) and expects the
 * credential in its JSON form (what PublicKeyCredential.toJSON() produces);
 * these helpers convert in both directions for browsers that lack
 * parseCreationOptionsFromJSON()/toJSON().
 */

export type PasskeyOptionsJSON = Record<string, unknown>;
export type PasskeyCredentialJSON = Record<string, unknown>;
export type PasskeyOptions = components['schemas']['PasskeyOptions'];

/**
 * POST /auth/passkey/options: assertion options for a passkey sign-in
 * (anonymous) or, with a session, a re-authentication bound to the account.
 */
export function passkeyOptions(email?: string): Promise<PasskeyOptions> {
  return apiData(api.POST('/auth/passkey/options', { body: email ? { email } : {} }));
}

function base64UrlToBuffer(value: string): ArrayBuffer {
  const base64 = value.replace(/-/g, '+').replace(/_/g, '/');
  const padded = base64 + '='.repeat((4 - (base64.length % 4)) % 4);
  const binary = atob(padded);
  const bytes = new Uint8Array(binary.length);
  for (let index = 0; index < binary.length; index += 1) bytes[index] = binary.charCodeAt(index);
  return bytes.buffer;
}

function bufferToBase64Url(buffer: ArrayBuffer | ArrayBufferView): string {
  const bytes =
    buffer instanceof ArrayBuffer
      ? new Uint8Array(buffer)
      : new Uint8Array(buffer.buffer, buffer.byteOffset, buffer.byteLength);
  let binary = '';
  for (const byte of bytes) binary += String.fromCharCode(byte);
  return btoa(binary).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
}

interface DescriptorJSON {
  type: string;
  id: string;
  transports?: string[];
}

function decodeDescriptors(list: unknown): PublicKeyCredentialDescriptor[] | undefined {
  if (!Array.isArray(list)) return undefined;
  return (list as DescriptorJSON[]).map((item) => ({
    type: 'public-key',
    id: base64UrlToBuffer(item.id),
    ...(item.transports ? { transports: item.transports as AuthenticatorTransport[] } : {}),
  }));
}

/** Whether this browser can create and use passkeys at all. */
export function isPasskeySupported(): boolean {
  return (
    typeof window !== 'undefined' &&
    typeof window.PublicKeyCredential === 'function' &&
    typeof navigator.credentials.get === 'function' &&
    typeof navigator.credentials.create === 'function'
  );
}

/** Whether the browser offers passkeys in the email field's autofill (conditional UI). */
export async function isConditionalMediationAvailable(): Promise<boolean> {
  if (!isPasskeySupported()) return false;
  const check = (
    window.PublicKeyCredential as unknown as {
      isConditionalMediationAvailable?: () => Promise<boolean>;
    }
  ).isConditionalMediationAvailable;
  if (typeof check !== 'function') return false;
  try {
    return await check();
  } catch {
    return false;
  }
}

/** PublicKeyCredentialCreationOptions from the API's JSON form. */
export function decodeCreationOptions(
  json: PasskeyOptionsJSON,
): PublicKeyCredentialCreationOptions {
  const { challenge, excludeCredentials, user, ...rest } = json;
  const userJson = user as { id: string; name: string; displayName: string };
  const options = {
    ...rest,
    challenge: base64UrlToBuffer(challenge as string),
    user: { ...userJson, id: base64UrlToBuffer(userJson.id) },
  } as PublicKeyCredentialCreationOptions;
  const exclude = decodeDescriptors(excludeCredentials);
  if (exclude) options.excludeCredentials = exclude;
  return options;
}

/** PublicKeyCredentialRequestOptions from the API's JSON form. */
export function decodeRequestOptions(json: PasskeyOptionsJSON): PublicKeyCredentialRequestOptions {
  const { challenge, allowCredentials, ...rest } = json;
  const options = {
    ...rest,
    challenge: base64UrlToBuffer(challenge as string),
  } as PublicKeyCredentialRequestOptions;
  const allow = decodeDescriptors(allowCredentials);
  if (allow) options.allowCredentials = allow;
  return options;
}

interface CredentialLike {
  id: string;
  rawId: ArrayBuffer;
  type: string;
  authenticatorAttachment?: string | null;
  response: AuthenticatorResponse;
  getClientExtensionResults?: () => AuthenticationExtensionsClientOutputs;
  toJSON?: () => PasskeyCredentialJSON;
}

/** The credential in its JSON form (toJSON() where available, else by hand). */
export function encodeCredential(credential: Credential): PasskeyCredentialJSON {
  const pk = credential as unknown as CredentialLike;
  if (typeof pk.toJSON === 'function') return pk.toJSON();
  const response: Record<string, unknown> = {
    clientDataJSON: bufferToBase64Url(pk.response.clientDataJSON),
  };
  const attestation = pk.response as Partial<AuthenticatorAttestationResponse>;
  const assertion = pk.response as Partial<AuthenticatorAssertionResponse>;
  if (attestation.attestationObject) {
    response.attestationObject = bufferToBase64Url(attestation.attestationObject);
    if (typeof attestation.getTransports === 'function') {
      response.transports = attestation.getTransports();
    }
  }
  if (assertion.authenticatorData && assertion.signature) {
    response.authenticatorData = bufferToBase64Url(assertion.authenticatorData);
    response.signature = bufferToBase64Url(assertion.signature);
    if (assertion.userHandle) response.userHandle = bufferToBase64Url(assertion.userHandle);
  }
  return {
    id: pk.id,
    rawId: bufferToBase64Url(pk.rawId),
    type: pk.type,
    ...(pk.authenticatorAttachment ? { authenticatorAttachment: pk.authenticatorAttachment } : {}),
    response,
    clientExtensionResults: pk.getClientExtensionResults?.() ?? {},
  };
}

/** Why a ceremony ended without a credential. */
export type PasskeyFailure = 'cancelled' | 'unsupported' | 'exists' | 'failed';

export class PasskeyError extends Error {
  readonly reason: PasskeyFailure;
  constructor(reason: PasskeyFailure, cause?: unknown) {
    super(`Passkey ceremony ${reason}`, cause === undefined ? undefined : { cause });
    this.name = 'PasskeyError';
    this.reason = reason;
  }
}

export function isPasskeyError(error: unknown): error is PasskeyError {
  return error instanceof PasskeyError;
}

function classify(error: unknown): PasskeyFailure {
  const name = error instanceof DOMException || error instanceof Error ? error.name : '';
  if (name === 'NotAllowedError' || name === 'AbortError') return 'cancelled';
  if (name === 'InvalidStateError') return 'exists';
  if (name === 'NotSupportedError' || name === 'SecurityError') return 'unsupported';
  return 'failed';
}

/** Creates a passkey for the API's creation options. */
export async function createPasskey(options: PasskeyOptionsJSON): Promise<PasskeyCredentialJSON> {
  if (!isPasskeySupported()) throw new PasskeyError('unsupported');
  let credential: Credential | null;
  try {
    credential = await navigator.credentials.create({ publicKey: decodeCreationOptions(options) });
  } catch (error) {
    throw new PasskeyError(classify(error), error);
  }
  if (!credential) throw new PasskeyError('cancelled');
  return encodeCredential(credential);
}

export interface GetPasskeyOptions {
  /** Conditional UI: resolve when the person picks a passkey from the email field's autofill. */
  conditional?: boolean;
  signal?: AbortSignal;
}

/** Asks the browser for an assertion for the API's request options. */
export async function getPasskey(
  options: PasskeyOptionsJSON,
  { conditional = false, signal }: GetPasskeyOptions = {},
): Promise<PasskeyCredentialJSON> {
  if (!isPasskeySupported()) throw new PasskeyError('unsupported');
  let credential: Credential | null;
  try {
    credential = await navigator.credentials.get({
      publicKey: decodeRequestOptions(options),
      ...(conditional ? { mediation: 'conditional' as CredentialMediationRequirement } : {}),
      ...(signal ? { signal } : {}),
    });
  } catch (error) {
    throw new PasskeyError(classify(error), error);
  }
  if (!credential) throw new PasskeyError('cancelled');
  return encodeCredential(credential);
}
