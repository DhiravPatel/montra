import type { EnvelopeBoard } from '@/features/cash-drawer/types';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Select } from '@/shared/components/Select';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useI18n } from '@/shared/i18n/I18nContext';
import { envelopeChoices, type EnvelopeShortfall, UNASSIGNED_ENVELOPE } from '../cashEnvelope';

/**
 * Cash Drawer envelope of a new cash expense (§7.3 C.4): Unassigned or an
 * active envelope, with what each holds. When the chosen one cannot pay
 * the expense the form shows the shortfall here: take the rest from another
 * envelope (never the paying one; no Unassigned when Unassigned pays) or let
 * it go below zero.
 */
export function CashEnvelopeField({
  board,
  failed,
  retrying,
  onRetry,
  value,
  onChange,
  warning,
  cover,
  onCoverChange,
  onCover,
  onAllowNegative,
  busy,
}: {
  board: EnvelopeBoard | undefined;
  /** The board could not be loaded: the server's default will be used. */
  failed: boolean;
  retrying: boolean;
  onRetry: () => void;
  value: string;
  onChange: (value: string) => void;
  warning: EnvelopeShortfall | null;
  cover: string;
  onCoverChange: (value: string) => void;
  /** Resend taking the shortfall from `cover` (an envelope ID or UNASSIGNED_ENVELOPE). */
  onCover: (cover: string) => void;
  onAllowNegative: () => void;
  busy: boolean;
}) {
  const { t } = useI18n();
  const formatMoney = useFormatMoney();
  if (failed && !board) {
    return (
      <Alert tone="warning" title={t('transactions.form.envelopeLoadFailedTitle')}>
        <p>{t('transactions.form.envelopeLoadFailed')}</p>
        <Button size="sm" variant="secondary" loading={retrying} onClick={onRetry}>
          {t('common.retry')}
        </Button>
      </Alert>
    );
  }
  if (!board) return null;
  const envelopes = envelopeChoices(board);
  if (envelopes.length === 0) return null;
  const options = [
    {
      value: UNASSIGNED_ENVELOPE,
      label: t('transactions.form.envelopeUnassigned', {
        balance: formatMoney(board.unassigned),
      }),
    },
    ...envelopes.map((e) => ({
      value: e.id,
      label: t('transactions.form.envelopeOption', {
        name: e.name,
        balance: formatMoney(e.balance),
      }),
    })),
  ];
  const coverOptions = options.filter((option) => option.value !== value);
  const coverValue = coverOptions.some((option) => option.value === cover)
    ? cover
    : (coverOptions[0]?.value ?? '');
  const paying =
    value === UNASSIGNED_ENVELOPE
      ? t('transactions.form.envelopeUnassignedName')
      : (envelopes.find((e) => e.id === value)?.name ?? '');
  return (
    <div className="space-y-3">
      <Select
        label={t('transactions.form.envelope')}
        help={t('transactions.form.envelopeHelp')}
        value={value}
        onChange={(event) => {
          onChange(event.target.value);
        }}
        options={options}
      />
      {warning ? (
        <Alert
          tone="warning"
          live="assertive"
          title={t('transactions.form.envelopeWarningTitle', { name: paying })}
        >
          <p>
            {t('transactions.form.envelopeWarningBody', {
              available: formatMoney({ amount: warning.available, currency: board.currency }),
              shortfall: formatMoney({ amount: warning.shortfall, currency: board.currency }),
            })}
          </p>
          {coverOptions.length > 0 ? (
            <Select
              label={t('transactions.form.envelopeCoverFrom')}
              value={coverValue}
              onChange={(event) => {
                onCoverChange(event.target.value);
              }}
              options={coverOptions}
            />
          ) : null}
          <div className="flex flex-wrap gap-2">
            {coverOptions.length > 0 ? (
              <Button
                loading={busy}
                onClick={() => {
                  onCover(coverValue);
                }}
              >
                {t('transactions.form.envelopeCover')}
              </Button>
            ) : null}
            <Button variant="secondary" loading={busy} onClick={onAllowNegative}>
              {t('transactions.form.envelopeAllowNegative')}
            </Button>
          </div>
        </Alert>
      ) : null}
    </div>
  );
}
