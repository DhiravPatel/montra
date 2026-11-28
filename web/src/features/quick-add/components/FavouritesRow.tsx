import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useId, useState } from 'react';
import { Link } from 'react-router';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { Icon } from '@/shared/components/Icon';
import { IconButton } from '@/shared/components/IconButton';
import { useToast } from '@/shared/components/toast/ToastContext';
import { paths } from '@/shared/config/paths';
import { invalidateFinance } from '@/shared/finance/keys';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useI18n } from '@/shared/i18n/I18nContext';
import { cx } from '@/shared/utils/cx';
import { quickAddApi, useQuickAddFavourites } from '../api';
import { amountRequiredField, quickAddErrorMessage } from '../errors';
import { typeIcon } from '../labels';
import { NAME_MAX, truncateRunes } from '../text';
import type {
  QuickAddSuggestion,
  QuickAddTemplate,
  QuickAddUseInput,
  QuickAddUseResult,
} from '../types';
import { useQuickUse } from '../useQuickUse';
import { NeedsFixingDialog } from './NeedsFixingDialog';
import { UseAmountDialog } from './UseAmountDialog';
import { UsedNotice } from './UsedNotice';

const pill =
  'inline-flex min-h-11 shrink-0 items-center gap-2 rounded-full border px-4 py-2 text-sm font-semibold whitespace-nowrap ' +
  'transition-colors duration-150 motion-reduce:transition-none';

/** A suggestion's name for a new template: the merchant, at most 40 characters. */
function suggestionName(s: QuickAddSuggestion): string {
  return truncateRunes(s.merchant.name, NAME_MAX);
}

/**
 * The favourites row (W4 §3) on Home and at the top of the add form: pinned
 * templates as one horizontally scrollable row of pills, then any "Save as
 * a favourite?" suggestions and a link to manage them. One row high, so it
 * never pushes the page's headline below the fold; it renders nothing while
 * loading, on error, and when there is nothing to show.
 */
export function FavouritesRow({ className }: { className?: string }) {
  const { t, formatLocale } = useI18n();
  const headingId = useId();
  const toast = useToast();
  const queryClient = useQueryClient();
  const formatMoney = useFormatMoney();
  const favourites = useQuickAddFavourites();
  const use = useQuickUse();
  const saveKey = useIdempotencyKey();
  const [asking, setAsking] = useState<QuickAddTemplate | null>(null);
  const [askError, setAskError] = useState<string | null>(null);
  const [fixing, setFixing] = useState<QuickAddTemplate | null>(null);
  const [used, setUsed] = useState<QuickAddUseResult | null>(null);

  const save = useMutation({
    mutationFn: (s: QuickAddSuggestion) =>
      quickAddApi.create(
        {
          name: suggestionName(s),
          type: s.type,
          account_id: s.account.id,
          category_id: s.category.id,
          merchant_id: s.merchant.id,
          amount: s.amount.amount,
          pin: (favourites.data?.favourites.length ?? 0) < (favourites.data?.max_pins ?? 8),
        },
        saveKey.key,
      ),
    onSuccess: (template) => {
      saveKey.renew();
      toast.show({
        tone: 'success',
        title: t('quickAdd.suggestion.saved', { name: template.name }),
      });
      void invalidateFinance(queryClient);
    },
    onError: (error) => {
      toast.show({ tone: 'danger', title: quickAddErrorMessage(error, t, formatLocale) });
    },
  });
  const dismiss = useMutation({
    mutationFn: (s: QuickAddSuggestion) =>
      quickAddApi.dismiss({
        type: s.type,
        merchant_id: s.merchant.id,
        category_id: s.category.id,
        amount: s.amount.amount,
        currency: s.amount.currency,
      }),
    onSuccess: () => {
      void invalidateFinance(queryClient);
    },
    onError: (error) => {
      toast.show({ tone: 'danger', title: quickAddErrorMessage(error, t, formatLocale) });
    },
  });

  const run = (template: QuickAddTemplate, body: QuickAddUseInput) => {
    if (use.isPending) return; // a second tap while the first is in flight records nothing
    use.mutate(
      { templateId: template.id, body },
      {
        onSuccess: (result) => {
          setAsking(null);
          setAskError(null);
          setUsed(result);
        },
        onError: (error) => {
          const field = amountRequiredField(error);
          if (field) {
            setAsking(template);
            return;
          }
          const message = quickAddErrorMessage(error, t, formatLocale);
          if (asking) setAskError(message);
          else toast.show({ tone: 'danger', title: message });
        },
      },
    );
  };

  const tap = (template: QuickAddTemplate) => {
    if (template.state === 'needs_fixing') {
      setFixing(template);
    } else if (template.one_tap) {
      run(template, {});
    } else {
      setAskError(null);
      setAsking(template);
    }
  };

  const data = favourites.data;
  const empty = !data || (data.favourites.length === 0 && data.suggestions.length === 0);
  return (
    <>
      {empty ? null : (
        <section aria-labelledby={headingId} className={cx('mb-6', className)}>
          <h2 id={headingId} className="sr-only">
            {t('quickAdd.row.title')}
          </h2>
          <ul className="-mx-1 flex gap-2 overflow-x-auto px-1 pb-1">
            {data.favourites.map((template) => {
              const broken = template.state === 'needs_fixing';
              const busy = use.isPending && use.variables.templateId === template.id;
              return (
                <li key={template.id} className="shrink-0">
                  <button
                    type="button"
                    aria-disabled={use.isPending || undefined}
                    aria-label={
                      broken
                        ? t('quickAdd.row.needsFixingLabel', { name: template.name })
                        : template.one_tap && template.amount
                          ? t('quickAdd.row.recordLabel', {
                              name: template.name,
                              amount: formatMoney(template.amount),
                            })
                          : t('quickAdd.row.askLabel', { name: template.name })
                    }
                    className={cx(
                      pill,
                      broken
                        ? 'border-warning bg-warning-soft text-fg'
                        : 'border-line-strong bg-surface text-fg hover:bg-surface-muted',
                    )}
                    onClick={() => {
                      tap(template);
                    }}
                  >
                    <Icon
                      name={busy ? 'clock' : broken ? 'alert-triangle' : typeIcon[template.type]}
                      className={cx('size-4', broken ? 'text-warning' : 'text-accent')}
                    />
                    <span>{template.name}</span>
                  </button>
                </li>
              );
            })}
            {data.suggestions.map((s) => (
              <li
                key={`${s.type}-${s.merchant.id}-${s.category.id}-${s.amount.amount_minor}`}
                className="flex shrink-0 items-center rounded-full border border-dashed border-line-strong bg-surface"
              >
                <button
                  type="button"
                  className={cx(pill, 'border-transparent text-fg hover:bg-surface-muted')}
                  aria-disabled={save.isPending || undefined}
                  aria-label={t('quickAdd.suggestion.saveLabel', {
                    name: s.merchant.name,
                    amount: formatMoney(s.amount),
                    times: s.times,
                  })}
                  onClick={() => {
                    if (!save.isPending) save.mutate(s);
                  }}
                >
                  <Icon name="bookmark" className="size-4 text-accent" />
                  <span>
                    {t('quickAdd.suggestion.save', {
                      name: s.merchant.name,
                      amount: formatMoney(s.amount),
                    })}
                  </span>
                </button>
                <IconButton
                  icon="x"
                  label={t('quickAdd.suggestion.dismissLabel', { name: s.merchant.name })}
                  onClick={() => {
                    if (!dismiss.isPending) dismiss.mutate(s);
                  }}
                />
              </li>
            ))}
            <li className="shrink-0">
              <Link
                to={paths.quickAdd}
                className={cx(pill, 'border-transparent text-accent hover:bg-surface-muted')}
              >
                <Icon name="sliders" className="size-4" />
                <span>{t('quickAdd.row.manage')}</span>
              </Link>
            </li>
          </ul>
        </section>
      )}
      <UseAmountDialog
        key={asking?.id ?? 'none'}
        template={asking}
        pending={use.isPending}
        error={askError}
        onOpenChange={(open) => {
          if (!open) setAsking(null);
        }}
        onSubmit={(body) => {
          if (asking) run(asking, body);
        }}
      />
      <NeedsFixingDialog
        template={fixing}
        onOpenChange={(open) => {
          if (!open) setFixing(null);
        }}
      />
      {used ? (
        <UsedNotice
          key={used.template.id + (used.transaction?.id ?? used.transfer?.id ?? '')}
          result={used}
          onClose={() => {
            setUsed(null);
          }}
        />
      ) : null}
    </>
  );
}
