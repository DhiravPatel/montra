import { useMutation } from '@tanstack/react-query';
import { useEffect, useRef, useState } from 'react';
import { Navigate, useLocation, useSearchParams } from 'react-router';
import { ApiError, hasErrorCode, isApiError } from '@/shared/api/errors';
import { sensitiveMutation } from '@/shared/api/mutationOptions';
import type { AuthResult } from '@/shared/api/types';
import { useAuth } from '@/shared/auth/AuthContext';
import { Alert } from '@/shared/components/Alert';
import { ButtonLink } from '@/shared/components/Button';
import { CopyButton } from '@/shared/components/CopyButton';
import { ErrorState, LoadingState } from '@/shared/components/states';
import { defaultSignedInPath, paths } from '@/shared/config/paths';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useT } from '@/shared/i18n/I18nContext';
import { authApi } from '../api';
import { AuthCard } from '../components/AuthCard';
import { MfaChallengeForm } from '../components/MfaChallengeForm';

type Outcome =
  | { kind: 'signed-in'; onboarding: boolean }
  | { kind: 'mfa'; token: string }
  | { kind: 'link-required'; email: string }
  | { kind: 'registration-required'; email: string }
  | { kind: 'linked'; email: string };

function outcomeOf(result: AuthResult): Outcome | null {
  switch (result.status) {
    case 'authenticated':
      return { kind: 'signed-in', onboarding: !(result.user?.onboarding_completed ?? true) };
    case 'mfa_required':
      return result.mfa_token ? { kind: 'mfa', token: result.mfa_token } : null;
    case 'link_required':
      return { kind: 'link-required', email: result.provider_email ?? '' };
    case 'registration_required':
      return { kind: 'registration-required', email: result.provider_email ?? '' };
    case 'linked':
      return { kind: 'linked', email: result.provider_email ?? '' };
    default:
      return null;
  }
}

/**
 * Where Google sends the browser back (AUTH-014). Posts the code and state
 * to the API exactly once, then signs in, asks for the second step, or
 * explains what to do next (existing account to link, no account yet,
 * started in the app).
 */
export function GoogleCallbackPage() {
  const t = useT();
  const { completeSignIn, refreshUser } = useAuth();
  const [params] = useSearchParams();
  const location = useLocation();
  const code = params.get('code') ?? '';
  const state = params.get('state') ?? '';
  const denied = params.get('error') !== null;
  const started = useRef(false);
  const [outcome, setOutcome] = useState<Outcome | null>(null);
  const [mfaRestarted, setMfaRestarted] = useState(false);

  useDocumentTitle(t('auth.google.callback.title'));

  const mutation = useMutation({
    ...sensitiveMutation,
    mutationFn: () => authApi.googleCallback(code, state),
  });
  const { mutateAsync } = mutation;

  useEffect(() => {
    if (!code || !state || denied || started.current) return;
    started.current = true; // the code is single use: post once, even under StrictMode
    void (async () => {
      try {
        const result = await mutateAsync();
        const next = outcomeOf(result);
        if (!next)
          throw new ApiError({ status: 0, code: 'UNKNOWN_ERROR', message: 'Unexpected answer.' });
        if (next.kind === 'signed-in') await completeSignIn();
        if (next.kind === 'linked') await refreshUser();
        setOutcome(next);
      } catch {
        // mutation.error carries the failure for the view below.
      }
    })();
  }, [code, state, denied, mutateAsync, completeSignIn, refreshUser]);

  if (outcome?.kind === 'signed-in') {
    return <Navigate to={outcome.onboarding ? paths.onboarding : defaultSignedInPath} replace />;
  }
  if (mfaRestarted) return <Navigate to={paths.signIn} replace />;

  let body;
  if (denied || !code || !state) {
    body = (
      <div className="space-y-5">
        <Alert tone="warning" live="polite" title={t('auth.google.callback.denied.title')}>
          {t('auth.google.callback.denied.body')}
        </Alert>
        <ButtonLink to={paths.signIn} className="w-full">
          {t('auth.google.callback.backToSignIn')}
        </ButtonLink>
      </div>
    );
  } else if (outcome?.kind === 'mfa') {
    body = (
      <MfaChallengeForm
        mfaToken={outcome.token}
        onRestart={() => {
          setMfaRestarted(true);
        }}
      />
    );
  } else if (outcome?.kind === 'link-required') {
    body = (
      <div className="space-y-5">
        <Alert tone="info" live="polite" title={t('auth.google.callback.linkRequired.title')}>
          {t('auth.google.callback.linkRequired.body', { email: outcome.email })}
        </Alert>
        <ButtonLink to={paths.signIn} state={{ email: outcome.email }} className="w-full">
          {t('auth.google.callback.backToSignIn')}
        </ButtonLink>
      </div>
    );
  } else if (outcome?.kind === 'registration-required') {
    body = (
      <div className="space-y-5">
        <Alert
          tone="info"
          live="polite"
          title={t('auth.google.callback.registrationRequired.title')}
        >
          {t('auth.google.callback.registrationRequired.body')}
        </Alert>
        <ButtonLink to={paths.signUp} state={{ email: outcome.email }} className="w-full">
          {t('auth.google.callback.goToSignUp')}
        </ButtonLink>
      </div>
    );
  } else if (outcome?.kind === 'linked') {
    body = (
      <div className="space-y-5">
        <Alert tone="success" live="polite" title={t('auth.google.callback.linked.title')}>
          {t('auth.google.callback.linked.body', { email: outcome.email })}
        </Alert>
        <ButtonLink to={paths.securitySettings} className="w-full">
          {t('auth.google.callback.openSecurity')}
        </ButtonLink>
      </div>
    );
  } else if (mutation.isError) {
    body = (
      <CallbackFailure
        error={mutation.error}
        pageUrl={window.location.origin + location.pathname + location.search}
      />
    );
  } else {
    body = <LoadingState label={t('auth.google.callback.pending')} />;
  }

  return <AuthCard title={t('auth.google.callback.title')}>{body}</AuthCard>;
}

function CallbackFailure({ error, pageUrl }: { error: unknown; pageUrl: string }) {
  const t = useT();
  const detail = isApiError(error) ? error.details[0]?.code : undefined;
  const back = (
    <ButtonLink to={paths.signIn} variant="secondary" className="w-full">
      {t('auth.google.callback.backToSignIn')}
    </ButtonLink>
  );
  if (hasErrorCode(error, 'CONFLICT') && detail === 'oauth_client_mismatch') {
    return (
      <div className="space-y-5">
        <Alert tone="info" live="polite" title={t('auth.google.callback.inApp.title')}>
          <p>{t('auth.google.callback.inApp.body')}</p>
        </Alert>
        <CopyButton value={pageUrl} label={t('auth.google.callback.copyLink')} size="md" />
        {back}
      </div>
    );
  }
  if (hasErrorCode(error, 'DOMAIN_RULE_VIOLATION') && detail === 'provider_email_unverified') {
    return (
      <div className="space-y-5">
        <Alert tone="warning" live="assertive" title={t('auth.google.callback.unverified.title')}>
          {t('auth.google.callback.unverified.body')}
        </Alert>
        {back}
      </div>
    );
  }
  if (hasErrorCode(error, 'GONE') || hasErrorCode(error, 'UNAUTHENTICATED')) {
    return (
      <div className="space-y-5">
        <Alert tone="warning" live="assertive" title={t('auth.google.callback.expired.title')}>
          {hasErrorCode(error, 'GONE')
            ? t('auth.google.callback.expired.body')
            : t('auth.google.callback.rejected')}
        </Alert>
        {back}
      </div>
    );
  }
  return (
    <div className="space-y-5">
      <ErrorState titleAs="h2" title={t('auth.google.callback.failed')} error={error} />
      {back}
    </div>
  );
}
