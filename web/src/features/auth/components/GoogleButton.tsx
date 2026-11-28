import { useMutation } from '@tanstack/react-query';
import { useState } from 'react';
import { hasErrorCode } from '@/shared/api/errors';
import { sensitiveMutation } from '@/shared/api/mutationOptions';
import { Button } from '@/shared/components/Button';
import { describeError } from '@/shared/i18n/describeError';
import { useT } from '@/shared/i18n/I18nContext';
import { useProviders } from '@/shared/auth/providers';
import { authApi, type GoogleStartRequest } from '../api';

interface GoogleButtonProps {
  /** Builds the start request; return null (with a reason) to stop, e.g. unticked consents. */
  request: () => GoogleStartRequest | null;
  onProblem: (message: string | null) => void;
}

/**
 * "Continue with Google" (AUTH-014). Shown only when GET /auth/providers
 * says Google is configured. Starts the code flow on the API (which binds a
 * state cookie) and sends the browser to Google; the callback route
 * finishes the sign-in.
 */
export function GoogleButton({ request, onProblem }: GoogleButtonProps) {
  const t = useT();
  const providers = useProviders();
  const [leaving, setLeaving] = useState(false);
  const start = useMutation({ ...sensitiveMutation, mutationFn: authApi.googleStart });

  if (!providers.data?.google) return null;

  const onClick = async () => {
    if (start.isPending || leaving) return;
    onProblem(null);
    const body = request();
    if (!body) return;
    try {
      const result = await start.mutateAsync(body);
      setLeaving(true);
      window.location.assign(result.authorization_url);
    } catch (error) {
      onProblem(
        hasErrorCode(error, 'NOT_FOUND') ? t('auth.google.unavailable') : describeError(error, t),
      );
    }
  };

  return (
    <Button
      type="button"
      variant="secondary"
      className="w-full"
      loading={start.isPending || leaving}
      onClick={() => void onClick()}
    >
      <GoogleMark />
      {t('auth.google.continue')}
    </Button>
  );
}

/** The four-colour "G" (decorative; the button text names the provider). */
function GoogleMark() {
  return (
    <svg aria-hidden="true" focusable="false" viewBox="0 0 24 24" className="size-4 shrink-0">
      <path
        fill="#4285F4"
        d="M23.5 12.3c0-.8-.1-1.6-.2-2.3H12v4.4h6.5a5.6 5.6 0 0 1-2.4 3.7v3h3.9c2.3-2.1 3.5-5.2 3.5-8.8z"
      />
      <path
        fill="#34A853"
        d="M12 24c3.2 0 6-1.1 8-2.9l-3.9-3a7.2 7.2 0 0 1-10.8-3.8H1.3v3.1A12 12 0 0 0 12 24z"
      />
      <path fill="#FBBC05" d="M5.3 14.3a7.2 7.2 0 0 1 0-4.6V6.6H1.3a12 12 0 0 0 0 10.8l4-3.1z" />
      <path
        fill="#EA4335"
        d="M12 4.8c1.8 0 3.4.6 4.6 1.8l3.4-3.4A12 12 0 0 0 1.3 6.6l4 3.1C6.2 6.9 8.9 4.8 12 4.8z"
      />
    </svg>
  );
}
