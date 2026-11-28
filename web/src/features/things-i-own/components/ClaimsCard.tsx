import { useState } from 'react';
import { useNavigate } from 'react-router';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Dialog } from '@/shared/components/Dialog';
import { Icon } from '@/shared/components/Icon';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { Select } from '@/shared/components/Select';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { TextArea } from '@/shared/components/TextArea';
import { TextField } from '@/shared/components/TextField';
import { TextLink } from '@/shared/components/TextLink';
import { ownedItemPath } from '@/shared/config/paths';
import { FormAlert } from '@/shared/forms/FormAlert';
import { formatLocalDate, isLocalDate, todayInTimeZone } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { ownedApi } from '../api';
import { CLAIM_STATUSES, claimKindLabel, claimStatusLook } from '../labels';
import type {
  OwnedClaim,
  OwnedClaimInput,
  OwnedClaimKind,
  OwnedClaimPatch,
  OwnedItemDetail,
  OwnedReplacementInput,
} from '../types';
import { DialogButtons } from './DialogButtons';
import { useItemAction } from './useItemAction';

type ManualStatus = (typeof CLAIM_STATUSES)[number];

function OpenClaimDialog({ item, onClose }: { item: OwnedItemDetail; onClose: () => void }) {
  const { t } = useI18n();
  const user = useCurrentUser();
  const today = todayInTimeZone(user.timezone);
  const [kind, setKind] = useState<OwnedClaimKind>('warranty');
  const [openedOn, setOpenedOn] = useState(today);
  const [reference, setReference] = useState('');
  const [issue, setIssue] = useState('');
  const [dateError, setDateError] = useState<string | undefined>();
  const action = useItemAction(
    item.id,
    (body: OwnedClaimInput) => ownedApi.openClaim(item.id, body),
    'thingsIOwn.claim.opened',
    onClose,
  );
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      busy={action.pending}
      title={t('thingsIOwn.claim.openTitle')}
      description={t('thingsIOwn.claim.openHelp')}
    >
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          if (!isLocalDate(openedOn) || openedOn > today) {
            setDateError(t('validation.dateInvalid'));
            return;
          }
          setDateError(undefined);
          action.run({
            version: item.version,
            kind,
            opened_on: openedOn,
            ...(reference.trim() ? { reference_label: reference.trim() } : {}),
            ...(issue.trim() ? { issue_description: issue.trim() } : {}),
          });
        }}
      >
        <FormAlert message={action.error} />
        <RadioGroup
          legend={t('thingsIOwn.claim.kind')}
          value={kind}
          onChange={setKind}
          options={(['warranty', 'insurance'] as const).map((value) => ({
            value,
            label: t(claimKindLabel[value]),
          }))}
        />
        <TextField
          label={t('thingsIOwn.claim.openedOn')}
          type="date"
          max={today}
          value={openedOn}
          error={dateError}
          onChange={(event) => {
            setOpenedOn(event.target.value);
          }}
        />
        <TextField
          label={t('thingsIOwn.claim.reference')}
          optional
          maxLength={40}
          autoComplete="off"
          help={t('thingsIOwn.claim.referenceHelp')}
          value={reference}
          onChange={(event) => {
            setReference(event.target.value);
          }}
        />
        <TextArea
          label={t('thingsIOwn.claim.issue')}
          optional
          maxLength={2000}
          value={issue}
          onChange={(event) => {
            setIssue(event.target.value);
          }}
        />
        <DialogButtons
          pending={action.pending}
          onCancel={onClose}
          submitLabel={t('thingsIOwn.claim.openSubmit')}
        />
      </form>
    </Dialog>
  );
}

function UpdateClaimDialog({
  item,
  claim,
  onClose,
}: {
  item: OwnedItemDetail;
  claim: OwnedClaim;
  onClose: () => void;
}) {
  const { t } = useI18n();
  const [status, setStatus] = useState<ManualStatus>(
    claim.status === 'replaced' ? 'repaired' : claim.status,
  );
  const [reference, setReference] = useState(claim.reference_label ?? '');
  const [issue, setIssue] = useState(claim.issue_description ?? '');
  const [outcome, setOutcome] = useState(claim.outcome ?? '');
  const action = useItemAction(
    item.id,
    (body: OwnedClaimPatch) => ownedApi.updateClaim(item.id, claim.id, body),
    'thingsIOwn.claim.updated',
    onClose,
  );
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      busy={action.pending}
      title={t('thingsIOwn.claim.updateTitle')}
    >
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          const patch: OwnedClaimPatch = { version: claim.version };
          if (status !== claim.status) patch.status = status;
          if (reference.trim() !== (claim.reference_label ?? ''))
            patch.reference_label = reference.trim();
          if (issue.trim() !== (claim.issue_description ?? ''))
            patch.issue_description = issue.trim();
          if (outcome.trim() !== (claim.outcome ?? '')) patch.outcome = outcome.trim();
          action.run(patch);
        }}
      >
        <FormAlert message={action.error} />
        <Select
          label={t('thingsIOwn.claim.status')}
          options={CLAIM_STATUSES.map((value) => ({
            value,
            label: t(claimStatusLook[value].label),
          }))}
          help={t('thingsIOwn.claim.statusHelp')}
          value={status}
          onChange={(event) => {
            const next = CLAIM_STATUSES.find((value) => value === event.target.value);
            if (next) setStatus(next);
          }}
        />
        <TextField
          label={t('thingsIOwn.claim.reference')}
          optional
          maxLength={40}
          autoComplete="off"
          value={reference}
          onChange={(event) => {
            setReference(event.target.value);
          }}
        />
        <TextArea
          label={t('thingsIOwn.claim.issue')}
          optional
          maxLength={2000}
          value={issue}
          onChange={(event) => {
            setIssue(event.target.value);
          }}
        />
        <TextArea
          label={t('thingsIOwn.claim.outcome')}
          optional
          maxLength={1000}
          value={outcome}
          onChange={(event) => {
            setOutcome(event.target.value);
          }}
        />
        <DialogButtons pending={action.pending} onCancel={onClose} submitLabel={t('common.save')} />
      </form>
    </Dialog>
  );
}

function ReplacementDialog({
  item,
  claim,
  onClose,
}: {
  item: OwnedItemDetail;
  claim: OwnedClaim;
  onClose: () => void;
}) {
  const { t } = useI18n();
  const user = useCurrentUser();
  const navigate = useNavigate();
  const idempotency = useIdempotencyKey();
  const today = todayInTimeZone(user.timezone);
  const [name, setName] = useState(item.name);
  const [model, setModel] = useState(item.model ?? '');
  const [serial, setSerial] = useState('');
  const [receivedOn, setReceivedOn] = useState(today);
  const [outcome, setOutcome] = useState('');
  const [nameError, setNameError] = useState<string | undefined>();
  const action = useItemAction(
    item.id,
    (body: OwnedReplacementInput) => ownedApi.replace(item.id, claim.id, body, idempotency.key),
    'thingsIOwn.claim.replacedDone',
    (created) => {
      idempotency.renew();
      onClose();
      void navigate(ownedItemPath(created.id));
    },
  );
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      busy={action.pending}
      title={t('thingsIOwn.claim.replaceTitle')}
      description={t('thingsIOwn.claim.replaceHelp')}
    >
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          if (!name.trim()) {
            setNameError(t('thingsIOwn.form.nameRequired'));
            return;
          }
          setNameError(undefined);
          action.run({
            version: claim.version,
            name: name.trim(),
            ...(model.trim() ? { model: model.trim() } : {}),
            ...(serial.trim() ? { serial_number: serial.trim() } : {}),
            ...(isLocalDate(receivedOn) ? { received_on: receivedOn } : {}),
            ...(outcome.trim() ? { outcome: outcome.trim() } : {}),
          });
        }}
      >
        <FormAlert message={action.error} />
        <TextField
          label={t('thingsIOwn.form.name')}
          maxLength={120}
          autoComplete="off"
          value={name}
          error={nameError}
          onChange={(event) => {
            setName(event.target.value);
          }}
        />
        <div className="grid gap-4 sm:grid-cols-2">
          <TextField
            label={t('thingsIOwn.form.model')}
            optional
            maxLength={80}
            autoComplete="off"
            value={model}
            onChange={(event) => {
              setModel(event.target.value);
            }}
          />
          <TextField
            label={t('thingsIOwn.form.serial')}
            optional
            maxLength={80}
            autoComplete="off"
            value={serial}
            onChange={(event) => {
              setSerial(event.target.value);
            }}
          />
        </div>
        <TextField
          label={t('thingsIOwn.claim.receivedOn')}
          type="date"
          max={today}
          value={receivedOn}
          onChange={(event) => {
            setReceivedOn(event.target.value);
          }}
        />
        <TextArea
          label={t('thingsIOwn.claim.outcome')}
          optional
          maxLength={1000}
          value={outcome}
          onChange={(event) => {
            setOutcome(event.target.value);
          }}
        />
        <DialogButtons
          pending={action.pending}
          onCancel={onClose}
          submitLabel={t('thingsIOwn.claim.replaceSubmit')}
        />
      </form>
    </Dialog>
  );
}

/** The claim log (spec §5.4 E): opened date, reference, status and outcome. */
export function ClaimsCard({ item, editable }: { item: OwnedItemDetail; editable: boolean }) {
  const { t, formatLocale } = useI18n();
  const [dialog, setDialog] = useState<
    { kind: 'open' } | { kind: 'update' | 'replace'; claim: OwnedClaim } | null
  >(null);
  const close = () => {
    setDialog(null);
  };
  return (
    <Card
      title={t('thingsIOwn.claim.title')}
      actions={
        editable ? (
          <Button
            variant="secondary"
            size="sm"
            onClick={() => {
              setDialog({ kind: 'open' });
            }}
          >
            <Icon name="plus" className="size-4" />
            {t('thingsIOwn.claim.open')}
          </Button>
        ) : undefined
      }
    >
      {item.claims.length === 0 ? (
        <p className="text-sm text-fg-muted">{t('thingsIOwn.claim.empty')}</p>
      ) : (
        <ul className="space-y-4">
          {item.claims.map((claim) => {
            const look = claimStatusLook[claim.status];
            const closed = claim.status === 'replaced';
            return (
              <li key={claim.id} className="space-y-1 border-b border-line pb-4 last:border-b-0">
                <div className="flex flex-wrap items-center gap-2">
                  <p className="font-semibold text-fg">{t(claimKindLabel[claim.kind])}</p>
                  <StatusBadge tone={look.tone} icon={look.icon}>
                    {t(look.label)}
                  </StatusBadge>
                </div>
                <p className="text-sm text-fg-muted">
                  {t('thingsIOwn.claim.openedText', {
                    date: formatLocalDate(claim.opened_on, formatLocale),
                  })}
                  {claim.closed_on
                    ? ` · ${t('thingsIOwn.claim.closedText', { date: formatLocalDate(claim.closed_on, formatLocale) })}`
                    : ''}
                  {claim.reference_label
                    ? ` · ${t('thingsIOwn.claim.referenceText', { reference: claim.reference_label })}`
                    : ''}
                </p>
                {claim.issue_description ? (
                  <p className="text-sm whitespace-pre-line break-words text-fg">
                    {claim.issue_description}
                  </p>
                ) : null}
                {claim.outcome ? (
                  <p className="text-sm whitespace-pre-line break-words text-fg">
                    {t('thingsIOwn.claim.outcomeText', { outcome: claim.outcome })}
                  </p>
                ) : null}
                {claim.replacement_item_id ? (
                  <p className="text-sm">
                    <TextLink to={ownedItemPath(claim.replacement_item_id)}>
                      {t('thingsIOwn.claim.openReplacement')}
                    </TextLink>
                  </p>
                ) : null}
                {editable && !closed ? (
                  <div className="flex flex-wrap gap-2 pt-1">
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => {
                        setDialog({ kind: 'update', claim });
                      }}
                    >
                      <Icon name="pencil" className="size-4" />
                      {t('thingsIOwn.claim.update', {
                        date: formatLocalDate(claim.opened_on, formatLocale),
                      })}
                    </Button>
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => {
                        setDialog({ kind: 'replace', claim });
                      }}
                    >
                      <Icon name="refresh" className="size-4" />
                      {t('thingsIOwn.claim.replace')}
                    </Button>
                  </div>
                ) : null}
              </li>
            );
          })}
        </ul>
      )}
      {dialog?.kind === 'open' ? <OpenClaimDialog item={item} onClose={close} /> : null}
      {dialog?.kind === 'update' ? (
        <UpdateClaimDialog item={item} claim={dialog.claim} onClose={close} />
      ) : null}
      {dialog?.kind === 'replace' ? (
        <ReplacementDialog item={item} claim={dialog.claim} onClose={close} />
      ) : null}
    </Card>
  );
}
