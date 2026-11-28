import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Spinner } from '@/shared/components/Spinner';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { isZeroDecimal } from '@/shared/formatting/decimal';
import { parseTimestamp } from '@/shared/formatting/dates';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useI18n } from '@/shared/i18n/I18nContext';
import { DisclosedRateText } from '@/features/fx/components/DisclosedRate';
import type { WishlistWaitBasis, WishlistWaitPreview } from '../types';
import { formatDecideAt, formatWaitHours } from '../wait';

/** Why the rule gives this wait: the tier, a longer category minimum and any exchange rate used. */
export function WaitBasis({
  basis,
  itemCurrency,
  categoryName,
}: {
  basis: WishlistWaitBasis;
  itemCurrency: string;
  categoryName?: string | undefined;
}) {
  const { t } = useI18n();
  const formatMoney = useFormatMoney();
  const lines: string[] = [];
  if (basis.tier_min && basis.tier_wait_hours) {
    lines.push(
      isZeroDecimal(basis.tier_min.amount)
        ? t('thinkTwice.basis.firstTier', { wait: formatWaitHours(t, basis.tier_wait_hours) })
        : t('thinkTwice.basis.tier', {
            amount: formatMoney(basis.tier_min),
            wait: formatWaitHours(t, basis.tier_wait_hours),
          }),
    );
  }
  if (basis.category_raised && basis.category_min_wait_hours) {
    lines.push(
      categoryName
        ? t('thinkTwice.basis.category', {
            category: categoryName,
            wait: formatWaitHours(t, basis.category_min_wait_hours),
          })
        : t('thinkTwice.basis.categoryGeneric', {
            wait: formatWaitHours(t, basis.category_min_wait_hours),
          }),
    );
  }
  return (
    <div className="space-y-2 text-sm text-fg-muted">
      {lines.map((line) => (
        <p key={line}>{line}</p>
      ))}
      {basis.rate && basis.compared_price && basis.rules_currency !== itemCurrency ? (
        <div className="space-y-1.5 border-s-2 border-accent py-1 ps-4">
          <p>
            {t('thinkTwice.basis.converted', {
              amount: formatMoney(basis.compared_price),
              currency: basis.rules_currency,
            })}
          </p>
          <DisclosedRateText rate={basis.rate} />
        </div>
      ) : null}
    </div>
  );
}

interface WaitPreviewProps {
  /** null until a valid price is entered. */
  preview: WishlistWaitPreview | undefined;
  hasPrice: boolean;
  loading: boolean;
  failed: boolean;
  onRetry: () => void;
  itemCurrency: string;
  categoryName?: string | undefined;
}

/** "Your rule: wait 3 days. You'll decide on Fri, 21 Nov." (live while the person types). */
export function WaitPreview({
  preview,
  hasPrice,
  loading,
  failed,
  onRetry,
  itemCurrency,
  categoryName,
}: WaitPreviewProps) {
  const { t, formatLocale } = useI18n();
  const user = useCurrentUser();
  let content;
  if (!hasPrice) {
    content = <p className="text-sm text-fg-muted">{t('thinkTwice.preview.needPrice')}</p>;
  } else if (failed) {
    content = (
      <div className="flex flex-wrap items-center gap-3">
        <p className="text-sm text-fg">{t('thinkTwice.preview.error')}</p>
        <Button variant="ghost" size="sm" onClick={onRetry}>
          {t('common.retry')}
        </Button>
      </div>
    );
  } else if (!preview) {
    content = <Spinner size="sm" label={t('thinkTwice.preview.loading')} />;
  } else if (preview.rule_hours === undefined) {
    content = (
      <Alert tone="warning" title={t('thinkTwice.preview.noRateTitle')}>
        {t('thinkTwice.preview.noRate', {
          currency: itemCurrency,
          rules: preview.basis.rules_currency,
        })}
      </Alert>
    );
  } else {
    const decideAt = parseTimestamp(preview.decide_at);
    content = (
      <div className="space-y-2">
        <p className="font-semibold text-fg">
          {t('thinkTwice.preview.rule', { wait: formatWaitHours(t, preview.rule_hours) })}
        </p>
        {decideAt ? (
          <p className="text-fg">
            {t('thinkTwice.preview.decideOn', {
              date: formatDecideAt(decideAt, formatLocale, user.timezone),
            })}
          </p>
        ) : null}
        <WaitBasis basis={preview.basis} itemCurrency={itemCurrency} categoryName={categoryName} />
      </div>
    );
  }
  return (
    <div aria-live="polite" aria-busy={loading || undefined} className="space-y-2">
      {content}
    </div>
  );
}
