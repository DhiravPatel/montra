import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { type ChangeEvent, type ReactNode, type SubmitEvent, useRef, useState } from 'react';
import { privacyApi } from '@/features/privacy/api';
import { consentVersion } from '@/features/privacy/consents';
import { privacyKeys } from '@/features/privacy/keys';
import { useAnnounce } from '@/shared/accessibility/AnnouncerContext';
import { hasErrorCode } from '@/shared/api/errors';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Checkbox } from '@/shared/components/Checkbox';
import { Icon } from '@/shared/components/Icon';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { EmptyState, ErrorState, LoadingState } from '@/shared/components/states';
import { TextArea } from '@/shared/components/TextArea';
import { TextField } from '@/shared/components/TextField';
import { useToast } from '@/shared/components/toast/ToastContext';
import { usePreferences } from '@/shared/finance/reference';
import { formatDateTime, parseTimestamp } from '@/shared/formatting/dates';
import { describeError } from '@/shared/i18n/describeError';
import { useI18n, useT } from '@/shared/i18n/I18nContext';
import { socialApi } from '../api';
import {
  CONTACT_HASH_LIMIT,
  type NormalizedContact,
  dedupeContacts,
  hashContacts,
  parseContactsText,
  pickContacts,
  supportsContactPicker,
} from '../contacts';
import { invalidateSocial, useFriendRequests, useFriendsList } from '../hooks';
import { socialKeys } from '../keys';
import { liveConnection, pendingRequestWith } from '../people';
import type { ContactDiscovery, ContactMatch } from '../types';
import { PersonActionsMenu } from './PersonActionsMenu';
import { PersonSummary } from './PersonSummary';

const CONSENT_TYPE = 'contacts_discovery';
const PHONE_MAX = 32;

/** The caller's contact discovery state (GET /social/contacts/discovery). */
function useContactDiscovery() {
  return useQuery({
    queryKey: socialKeys.contactDiscovery(),
    queryFn: ({ signal }) => socialApi.contactDiscovery(signal),
  });
}

/** The consent toggle, with the exact statements of what is hashed, stored, matched and how to withdraw. */
function ConsentSection({ state }: { state: ContactDiscovery }) {
  const { t, formatLocale } = useI18n();
  const user = useCurrentUser();
  const toast = useToast();
  const queryClient = useQueryClient();
  const consents = useQuery({
    queryKey: privacyKeys.consents(),
    queryFn: ({ signal }) => privacyApi.consents(false, signal),
    enabled: state.consented,
  });
  const active = consents.data?.find(
    (consent) => consent.consent_type === CONSENT_TYPE && !consent.revoked_at && !consent.scope,
  );
  const change = useMutation({
    mutationFn: async (give: boolean) => {
      if (give) {
        const legal = await queryClient.query({
          queryKey: privacyKeys.legal(),
          queryFn: ({ signal }) => privacyApi.legal(signal),
          staleTime: 10 * 60_000,
        });
        // The API accepts only the current wording; the state names it too.
        const version = consentVersion(legal, CONSENT_TYPE) ?? state.consent_version;
        await privacyApi.grant({ consent_type: CONSENT_TYPE, version });
      } else {
        await privacyApi.revoke(CONSENT_TYPE);
      }
    },
    onSuccess: (_data, give) => {
      toast.show({
        tone: 'success',
        title: give ? t('social.contacts.turnedOn') : t('social.contacts.turnedOff'),
        description: give ? t('social.contacts.turnedOnBody') : t('social.contacts.turnedOffBody'),
      });
    },
    onError: (error) => {
      if (hasErrorCode(error, 'VALIDATION_ERROR'))
        void queryClient.invalidateQueries({ queryKey: privacyKeys.legal() });
      toast.show({
        tone: 'danger',
        title: t('social.contacts.changeFailed'),
        description: describeError(error, t),
      });
    },
    onSettled: () =>
      Promise.all([
        queryClient.invalidateQueries({ queryKey: socialKeys.contactDiscovery() }),
        queryClient.invalidateQueries({ queryKey: privacyKeys.consents() }),
      ]),
  });
  const granted = parseTimestamp(active?.granted_at);
  return (
    <section aria-labelledby="contacts-how" className="space-y-4">
      <h3 id="contacts-how" className="font-semibold text-fg">
        {t('social.contacts.how')}
      </h3>
      <ul className="list-disc space-y-1.5 ps-5 text-sm text-fg">
        <li>{t('social.contacts.howHashed')}</li>
        <li>{t('social.contacts.howStored')}</li>
        <li>{t('social.contacts.howTwoSided')}</li>
        <li>{t('social.contacts.howWithdraw')}</li>
      </ul>
      <Checkbox
        label={t('social.contacts.consentLabel')}
        description={
          state.consented
            ? active && granted
              ? t('social.contacts.consentOn', {
                  date: formatDateTime(granted, formatLocale, user.timezone),
                  version: active.version,
                })
              : undefined
            : t('social.contacts.consentOff')
        }
        checked={state.consented}
        disabled={change.isPending}
        onChange={(event: ChangeEvent<HTMLInputElement>) => {
          change.mutate(event.target.checked);
        }}
      />
    </section>
  );
}

/** Optional phone number: the only way to be found by number. */
function PhoneSection({ state }: { state: ContactDiscovery }) {
  const t = useT();
  const toast = useToast();
  const queryClient = useQueryClient();
  const [value, setValue] = useState(state.phone_number ?? '');
  const [error, setError] = useState<string | undefined>(undefined);
  const save = useMutation({
    mutationFn: (phone_number: string) => socialApi.updateProfile({ phone_number }),
    onSuccess: (profile, sent) => {
      setValue(profile.phone_number ?? '');
      toast.show({
        tone: 'success',
        title: sent === '' ? t('social.contacts.phone.removed') : t('social.contacts.phone.saved'),
      });
      queryClient.setQueryData(socialKeys.profile(), profile);
    },
    onError: (failure) => {
      if (
        hasErrorCode(failure, 'VALIDATION_ERROR') &&
        failure.details.some((detail) => detail.field === 'body.phone_number')
      ) {
        setError(t('social.contacts.phone.invalid'));
      } else {
        setError(describeError(failure, t));
      }
    },
    onSettled: () => queryClient.invalidateQueries({ queryKey: socialKeys.contactDiscovery() }),
  });
  const onSubmit = (event: SubmitEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (save.isPending) return;
    setError(undefined);
    save.mutate(value.trim());
  };
  return (
    <section aria-labelledby="contacts-phone" className="space-y-3">
      <h3 id="contacts-phone" className="font-semibold text-fg">
        {t('social.contacts.phone.title')}
      </h3>
      <p className="text-sm text-fg-muted">{t('social.contacts.phone.optional')}</p>
      <p className="text-sm text-fg">
        {state.phone_number
          ? t('social.contacts.phone.current', { number: state.phone_number })
          : t('social.contacts.phone.none')}
      </p>
      <form
        noValidate
        onSubmit={onSubmit}
        className="flex flex-col gap-3 sm:flex-row sm:items-start"
      >
        <TextField
          className="min-w-0 flex-1"
          label={t('social.contacts.phone.label')}
          help={t('social.contacts.phone.help')}
          error={error}
          value={value}
          maxLength={PHONE_MAX}
          type="tel"
          autoComplete="tel"
          onChange={(event) => {
            setValue(event.target.value);
          }}
        />
        <div className="flex gap-2 sm:mt-7">
          <Button type="submit" variant="secondary" loading={save.isPending}>
            {t('social.contacts.phone.save')}
          </Button>
          {state.phone_number ? (
            <Button
              type="button"
              variant="ghost"
              disabled={save.isPending}
              onClick={() => {
                setError(undefined);
                save.mutate('');
              }}
            >
              {t('social.contacts.phone.remove')}
            </Button>
          ) : null}
        </div>
      </form>
    </section>
  );
}

/** One person found among your contacts, with the action that fits how you relate. */
function MatchedPerson({
  person,
  onShowRequests,
}: {
  person: ContactMatch;
  onShowRequests: () => void;
}) {
  const t = useT();
  const toast = useToast();
  const queryClient = useQueryClient();
  const friends = useFriendsList();
  const requests = useFriendRequests();
  const [problem, setProblem] = useState<string | null>(null);
  const send = useMutation({
    mutationFn: () => socialApi.send({ user_id: person.user_id }),
    onSettled: () => invalidateSocial(queryClient),
  });
  const connection = liveConnection(person, friends.data, requests.data);
  const pending = pendingRequestWith(requests.data, person.user_id);
  const name = person.display_name;
  let status: ReactNode = null;
  if (connection === 'friend') {
    status = (
      <StatusBadge tone="success" icon="users">
        {t('social.find.status.friend')}
      </StatusBadge>
    );
  } else if (connection === 'request_sent') {
    status = (
      <StatusBadge tone="info" icon="clock">
        {t('social.find.status.sent')}
      </StatusBadge>
    );
  } else if (connection === 'request_received') {
    status = (
      <StatusBadge tone="info" icon="inbox">
        {t('social.find.status.received')}
      </StatusBadge>
    );
  }
  return (
    <li
      aria-label={t('social.find.resultLabel', { name })}
      className="space-y-3 rounded-lg bg-surface-muted p-4"
    >
      <div className="flex items-start justify-between gap-3">
        <PersonSummary person={person}>{status}</PersonSummary>
        <PersonActionsMenu person={person} />
      </div>
      <p className="text-xs text-fg-muted">
        {person.matched_by === 'phone'
          ? t('social.contacts.matchedBy.phone')
          : t('social.contacts.matchedBy.email')}
      </p>
      {connection === 'none' ? (
        <Button
          size="sm"
          loading={send.isPending}
          aria-label={t('social.send.actionTo', { name })}
          onClick={() => {
            setProblem(null);
            send.mutate(undefined, {
              onSuccess: (request) => {
                toast.show({
                  tone: 'success',
                  title:
                    request.status === 'accepted'
                      ? t('social.requests.accepted', { name })
                      : t('social.send.done', { name }),
                });
              },
              onError: (error) => {
                setProblem(describeError(error, t));
              },
            });
          }}
        >
          <Icon name="user-plus" className="size-4" />
          {t('social.send.action')}
        </Button>
      ) : connection === 'friend' ? null : (
        <Button variant="secondary" size="sm" onClick={onShowRequests}>
          <Icon name="inbox" className="size-4" />
          {pending ? t('social.find.viewRequests') : t('social.find.viewRequests')}
        </Button>
      )}
      {problem ? (
        <Alert tone="danger" live="assertive">
          {problem}
        </Alert>
      ) : null}
    </li>
  );
}

interface Outcome {
  matches: ContactMatch[];
  sent: number;
  capped: boolean;
}

/** Collect contacts (picker, paste or CSV), hash them here, send hashes, show who matched. */
function SearchSection({
  state,
  onShowRequests,
}: {
  state: ContactDiscovery;
  onShowRequests: () => void;
}) {
  const t = useT();
  const announce = useAnnounce();
  const queryClient = useQueryClient();
  const preferences = usePreferences();
  const region = preferences.data?.country ?? 'IN';
  const fileRef = useRef<HTMLInputElement>(null);
  const [text, setText] = useState('');
  const [picked, setPicked] = useState<NormalizedContact[]>([]);
  const [skipped, setSkipped] = useState(0);
  const [notice, setNotice] = useState<string | null>(null);
  const [outcome, setOutcome] = useState<Outcome | null>(null);
  const [error, setError] = useState<unknown>(null);
  const [working, setWorking] = useState(false);
  const picker = supportsContactPicker();

  const gather = (): NormalizedContact[] => {
    const parsed = parseContactsText(text, region);
    setSkipped(parsed.skipped);
    return dedupeContacts([...picked, ...parsed.contacts]);
  };

  const run = async () => {
    if (working) return;
    setNotice(null);
    setError(null);
    const contacts = gather();
    if (contacts.length === 0) {
      setNotice(t('social.contacts.nothingToSend'));
      return;
    }
    setWorking(true);
    try {
      // Hashing happens here; the contacts themselves stay in this tab's memory.
      const hashes = await hashContacts(contacts);
      const matches = await socialApi.matchContacts(hashes);
      setOutcome({ matches, sent: hashes.length, capped: contacts.length > CONTACT_HASH_LIMIT });
      announce(t('social.contacts.foundAnnouncement', { count: matches.length }));
      await queryClient.invalidateQueries({ queryKey: socialKeys.contactDiscovery() });
    } catch (failure) {
      setError(failure);
      announce(describeError(failure, t), 'assertive');
    } finally {
      setWorking(false);
    }
  };

  const onPick = async () => {
    setNotice(null);
    try {
      const contacts = await pickContacts(region);
      setPicked((current) => dedupeContacts([...current, ...contacts]));
    } catch (failure) {
      setError(failure);
    }
  };

  const onFile = async (event: ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0];
    if (!file) return;
    const content = await file.text();
    const parsed = parseContactsText(content, region);
    if (parsed.contacts.length === 0) setNotice(t('social.contacts.source.csvNone'));
    setPicked((current) => dedupeContacts([...current, ...parsed.contacts]));
    event.target.value = '';
  };

  let result: ReactNode = null;
  if (error) {
    const message = hasErrorCode(error, 'RATE_LIMITED')
      ? t('social.contacts.rateLimited')
      : hasErrorCode(error, 'CONSENT_REQUIRED')
        ? t('social.contacts.consentRequiredError')
        : null;
    result = message ? (
      <Alert tone="warning" live="assertive" title={t('social.contacts.error')}>
        {message}
      </Alert>
    ) : (
      <ErrorState
        title={t('social.contacts.error')}
        titleAs="p"
        error={error}
        retrying={working}
        onRetry={() => void run()}
      />
    );
  } else if (working) {
    result = <LoadingState label={t('social.contacts.finding')} />;
  } else if (outcome) {
    result = (
      <div className="space-y-3">
        <p className="text-sm text-fg-muted">
          {t('social.contacts.sent', { count: outcome.sent })}{' '}
          {outcome.capped ? t('social.contacts.capped', { max: CONTACT_HASH_LIMIT }) : null}
        </p>
        {outcome.matches.length === 0 ? (
          <EmptyState
            icon="users"
            titleAs="p"
            title={t('social.contacts.none')}
            description={t('social.contacts.noneBody')}
          />
        ) : (
          <>
            <h3 className="font-semibold text-fg">{t('social.contacts.results')}</h3>
            <ul className="space-y-3">
              {outcome.matches.map((person) => (
                <MatchedPerson
                  key={person.user_id}
                  person={person}
                  onShowRequests={onShowRequests}
                />
              ))}
            </ul>
          </>
        )}
        <p className="text-xs text-fg-muted">{t('social.contacts.notTold')}</p>
      </div>
    );
  }

  return (
    <section aria-labelledby="contacts-source" className="space-y-4">
      <h3 id="contacts-source" className="font-semibold text-fg">
        {t('social.contacts.source.title')}
      </h3>
      {picker ? (
        <div className="space-y-1">
          <Button type="button" variant="secondary" onClick={() => void onPick()}>
            <Icon name="users" className="size-4" />
            {t('social.contacts.source.picker')}
          </Button>
          <p className="text-sm text-fg-muted">{t('social.contacts.source.pickerHelp')}</p>
        </div>
      ) : (
        <p className="text-sm text-fg-muted">{t('social.contacts.source.pickerUnavailable')}</p>
      )}
      <TextArea
        label={t('social.contacts.source.pasteLabel')}
        help={t('social.contacts.source.pasteHelp', { region })}
        rows={4}
        value={text}
        onChange={(event) => {
          setText(event.target.value);
        }}
      />
      <div className="space-y-1">
        <input
          ref={fileRef}
          type="file"
          accept=".csv,text/csv,text/plain,.vcf,text/vcard"
          className="sr-only"
          aria-label={t('social.contacts.source.csv')}
          onChange={(event) => void onFile(event)}
        />
        <Button type="button" variant="ghost" size="sm" onClick={() => fileRef.current?.click()}>
          <Icon name="upload" className="size-4" />
          {t('social.contacts.source.csv')}
        </Button>
        <p className="text-sm text-fg-muted">{t('social.contacts.source.csvHelp')}</p>
      </div>
      {picked.length > 0 ? (
        <p className="text-sm text-fg">
          {t('social.contacts.sent', { count: picked.length }).replace(/\.$/, '')}
        </p>
      ) : null}
      {skipped > 0 ? (
        <p className="text-sm text-fg-muted">{t('social.contacts.skipped', { count: skipped })}</p>
      ) : null}
      {notice ? (
        <Alert tone="info" live="polite">
          {notice}
        </Alert>
      ) : null}
      <div className="flex flex-wrap items-center gap-3">
        <Button
          type="button"
          loading={working}
          disabled={!state.consented}
          onClick={() => void run()}
        >
          <Icon name="search" className="size-4" />
          {t('social.contacts.find')}
        </Button>
        <span className="text-sm text-fg-muted">
          {state.consented
            ? t('social.contacts.remaining', { count: state.remaining_today })
            : t('social.contacts.needConsent')}
        </span>
      </div>
      {result}
    </section>
  );
}

/**
 * "Find friends from your contacts" (FRND-003). Contacts are read and hashed
 * in the browser; only SHA-256 hashes are sent, and only when the person
 * turned on the two-sided contacts_discovery consent. The card states what
 * is hashed, what is stored, that matching is two-sided, how to withdraw,
 * and that contacts are never uploaded or kept.
 */
export function ContactDiscoveryCard({ onShowRequests }: { onShowRequests: () => void }) {
  const t = useT();
  const state = useContactDiscovery();

  let body: ReactNode;
  if (state.isPending) {
    body = <LoadingState label={t('social.contacts.finding')} />;
  } else if (state.isError) {
    body = (
      <ErrorState
        title={t('social.contacts.error')}
        titleAs="p"
        error={state.error}
        retrying={state.isFetching}
        onRetry={() => {
          void state.refetch();
        }}
      />
    );
  } else if (!state.data.available) {
    body = <Alert tone="info">{t('social.contacts.unavailable')}</Alert>;
  } else {
    const kinds = state.data.findable_by.map((kind) =>
      kind === 'phone' ? t('social.contacts.kind.phone') : t('social.contacts.kind.email'),
    );
    body = (
      <div className="space-y-6">
        <ConsentSection state={state.data} />
        <p className="text-sm text-fg">
          {kinds.length > 0
            ? t('social.contacts.findableBy', { kinds: kinds.join(', ') })
            : t('social.contacts.findableByNone')}
        </p>
        <PhoneSection state={state.data} />
        <SearchSection state={state.data} onShowRequests={onShowRequests} />
      </div>
    );
  }

  return (
    <Card title={t('social.contacts.title')} description={t('social.contacts.description')}>
      {body}
    </Card>
  );
}
