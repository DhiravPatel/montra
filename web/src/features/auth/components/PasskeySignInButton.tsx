import { useMutation } from '@tanstack/react-query';
import { useCallback, useEffect, useRef, useState } from 'react';
import { hasErrorCode } from '@/shared/api/errors';
import { sensitiveMutation } from '@/shared/api/mutationOptions';
import { useAuth } from '@/shared/auth/AuthContext';
import { Button } from '@/shared/components/Button';
import { describeError } from '@/shared/i18n/describeError';
import { useT } from '@/shared/i18n/I18nContext';
import { authApi } from '../api';
import {
  getPasskey,
  isConditionalMediationAvailable,
  isPasskeyError,
  isPasskeySupported,
  passkeyOptions,
} from '@/shared/auth/webauthn';

interface PasskeySignInButtonProps {
  /** Reports a failure the sign-in page should show (null clears it). */
  onProblem: (message: string | null) => void;
  /** Reports LOGIN_THROTTLED / RATE_LIMITED answers so the page can wait. */
  onRateLimited?: (error: unknown) => void;
}

/**
 * "Sign in with a passkey" (AUTH-014): a button for an explicit ceremony,
 * plus conditional UI when the browser supports it, so the email field's
 * autofill offers the person's passkeys for this site. Renders nothing in
 * browsers without WebAuthn.
 */
export function PasskeySignInButton({ onProblem, onRateLimited }: PasskeySignInButtonProps) {
  const t = useT();
  const { completeSignIn, clearNotice } = useAuth();
  const [supported] = useState(isPasskeySupported);
  const conditional = useRef<AbortController | null>(null);
  // The explicit (button) ceremony shows a pending state; the silent
  // conditional-UI request does not.
  const [explicit, setExplicit] = useState(false);

  const signIn = useMutation({
    ...sensitiveMutation,
    mutationFn: async ({
      conditionalUI,
      signal,
    }: {
      conditionalUI: boolean;
      signal?: AbortSignal;
    }) => {
      const { challenge_id, options } = await passkeyOptions();
      const credential = await getPasskey(options, {
        conditional: conditionalUI,
        ...(signal ? { signal } : {}),
      });
      return authApi.passkeyLogin(challenge_id, credential);
    },
  });

  const run = useCallback(
    async (conditionalUI: boolean, signal?: AbortSignal) => {
      onProblem(null);
      try {
        const result = await signIn.mutateAsync({ conditionalUI, signal });
        if (result.status !== 'authenticated') {
          onProblem(t('auth.passkey.failed'));
          return;
        }
        clearNotice();
        await completeSignIn();
      } catch (error) {
        if (isPasskeyError(error)) {
          // Cancelling the browser prompt (or aborting conditional UI) is not an error to show.
          if (error.reason === 'cancelled') return;
          onProblem(
            error.reason === 'unsupported'
              ? t('auth.passkey.unsupported')
              : t('auth.passkey.failed'),
          );
          return;
        }
        onRateLimited?.(error);
        if (hasErrorCode(error, 'UNAUTHENTICATED')) onProblem(t('auth.passkey.failed'));
        else if (hasErrorCode(error, 'MFA_CHALLENGE_EXPIRED')) onProblem(t('auth.passkey.expired'));
        else onProblem(describeError(error, t));
      }
    },
    [signIn, onProblem, onRateLimited, clearNotice, completeSignIn, t],
  );

  // Conditional UI: one pending request per page; cancelled when the person
  // clicks the button (a second active request is not allowed) or leaves.
  useEffect(() => {
    if (!supported) return;
    let cancelled = false;
    const controller = new AbortController();
    void isConditionalMediationAvailable().then((available) => {
      if (!available || cancelled) return;
      conditional.current = controller;
      void run(true, controller.signal).finally(() => {
        if (conditional.current === controller) conditional.current = null;
      });
    });
    return () => {
      cancelled = true;
      controller.abort();
    };
    // Runs once per mount: the conditional request outlives re-renders.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [supported]);

  if (!supported) return null;

  return (
    <Button
      type="button"
      variant="secondary"
      className="w-full"
      loading={explicit}
      onClick={() => {
        if (explicit) return;
        conditional.current?.abort();
        conditional.current = null;
        setExplicit(true);
        void run(false).finally(() => {
          setExplicit(false);
        });
      }}
    >
      {explicit ? t('auth.passkey.pending') : t('auth.passkey.signIn')}
    </Button>
  );
}
