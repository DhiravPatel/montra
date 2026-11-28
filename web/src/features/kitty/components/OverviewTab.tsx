import { Card } from '@/shared/components/Card';
import { Disclosure } from '@/shared/components/Disclosure';
import { Fact, Facts } from '@/shared/components/Facts';
import { MoneyText } from '@/shared/components/MoneyText';
import { ProgressMeter } from '@/shared/components/ProgressMeter';
import { formatDateTime, parseTimestamp } from '@/shared/formatting/dates';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useI18n } from '@/shared/i18n/I18nContext';
import { usePersonName } from '../person';
import { shareBp } from '../progress';
import type { KittyDetail, Money } from '../types';

function BreakdownRow({ label, money, sign }: { label: string; money: Money; sign: string }) {
  return (
    <div className="flex flex-wrap justify-between gap-3 py-2">
      <dt className="text-fg-muted">
        <span aria-hidden="true" className="me-1 inline-block w-3 text-center">
          {sign}
        </span>
        {label}
      </dt>
      <dd>
        <MoneyText money={money} />
      </dd>
    </div>
  );
}

/** Cash on hand and how it was worked out from the records (server figures only). */
export function CashCard({ kitty }: { kitty: KittyDetail }) {
  const { t } = useI18n();
  const formatMoney = useFormatMoney();
  const { cash } = kitty;
  return (
    <Card title={t('kitty.overview.cashTitle')} description={t('kitty.overview.cashBody')}>
      <div className="space-y-4">
        {/* The kitty's headline figure: the one hero surface on this screen. */}
        <div className="hero-surface space-y-5 rounded-2xl p-5 sm:p-7">
          <p
            className="text-4xl font-extrabold tracking-tight text-fg sm:text-5xl"
            data-testid="cash-on-hand"
          >
            <MoneyText money={kitty.cash_on_hand} />
          </p>
          {kitty.alert_level ? (
            <div className="space-y-2">
              <ProgressMeter
                size="sm"
                label={t('kitty.overview.alertMeter')}
                percentBp={shareBp(kitty.cash_on_hand, kitty.alert_level)}
                tone={kitty.low_balance ? 'warning' : 'success'}
                valueText={t('kitty.overview.alertAt', {
                  cash: formatMoney(kitty.cash_on_hand),
                  amount: formatMoney(kitty.alert_level),
                })}
              />
              <p className="text-sm text-fg-muted">
                {kitty.low_balance
                  ? t('kitty.overview.belowAlert')
                  : t('kitty.overview.aboveAlert')}{' '}
                <MoneyText money={kitty.alert_level} />
              </p>
            </div>
          ) : null}
        </div>
        <Disclosure summary={t('kitty.overview.howWorkedOut')}>
          <dl className="divide-y divide-line text-sm">
            <BreakdownRow
              label={t('kitty.cash.contributions')}
              money={cash.contributions}
              sign="+"
            />
            <BreakdownRow label={t('kitty.cash.expenses')} money={cash.expenses} sign="−" />
            <BreakdownRow label={t('kitty.cash.advances')} money={cash.advances} sign="+" />
            <BreakdownRow label={t('kitty.cash.refunds')} money={cash.refunds} sign="−" />
            <BreakdownRow label={t('kitty.cash.topUps')} money={cash.top_ups} sign="+" />
            <BreakdownRow
              label={t('kitty.cash.discrepancies')}
              money={cash.discrepancies}
              sign="±"
            />
            <BreakdownRow label={t('kitty.cash.carry')} money={cash.carry} sign="±" />
            <div className="flex flex-wrap justify-between gap-3 py-2 font-bold">
              <dt>{t('kitty.cash.total')}</dt>
              <dd>
                <MoneyText money={cash.total} />
              </dd>
            </div>
          </dl>
          <p className="mt-2 text-sm text-fg-muted">{t('kitty.cash.formula')}</p>
        </Disclosure>
      </div>
    </Card>
  );
}

/** What I pledged, put in and used: my position in this kitty. */
export function MyPositionCard({ kitty }: { kitty: KittyDetail }) {
  const { t } = useI18n();
  if (kitty.my_role === 'viewer') {
    return (
      <Card title={t('kitty.overview.myTitle')}>
        <p className="text-sm text-fg-muted">{t('kitty.overview.notInKitty')}</p>
      </Card>
    );
  }
  const positive = kitty.my_net.amount_minor > 0;
  const negative = kitty.my_net.amount_minor < 0;
  return (
    <Card title={t('kitty.overview.myTitle')} description={t('kitty.overview.myBody')}>
      <div className="space-y-4">
        <p className="text-sm text-fg">
          {t('kitty.overview.yourPledge')} <MoneyText money={kitty.my_pledge} /> ·{' '}
          {t('kitty.overview.confirmed')} <MoneyText money={kitty.my_confirmed} />
        </p>
        <Facts>
          <Fact label={t('kitty.overview.waiting')}>
            <MoneyText money={kitty.my_pending} />
          </Fact>
          <Fact label={t('kitty.overview.position')}>
            <MoneyText money={kitty.my_position} emphasis="signed" />
          </Fact>
          {kitty.my_advances.amount_minor !== 0 ? (
            <Fact label={t('kitty.overview.advances')}>
              <MoneyText money={kitty.my_advances} />
            </Fact>
          ) : null}
          <Fact label={t('kitty.overview.net')}>
            <MoneyText money={kitty.my_net} emphasis="signed" />
          </Fact>
        </Facts>
        <p className="text-sm text-fg">
          {positive
            ? t('kitty.overview.owesYou')
            : negative
              ? t('kitty.overview.youOwe')
              : t('kitty.overview.even')}
        </p>
      </div>
    </Card>
  );
}

/** Top-up requests (each member's share for the holder and admins; your own share otherwise). */
export function TopUpsCard({ kitty }: { kitty: KittyDetail }) {
  const { t, formatLocale } = useI18n();
  const name = usePersonName();
  if (kitty.top_ups.length === 0) return null;
  return (
    <Card title={t('kitty.topUp.listTitle')}>
      <ul className="divide-y divide-line">
        {kitty.top_ups.map((topUp) => {
          const at = parseTimestamp(topUp.created_at);
          return (
            <li key={topUp.id} className="space-y-2 py-3.5 first:pt-0 last:pb-0">
              <p className="text-sm text-fg">
                <MoneyText money={topUp.total} className="font-semibold" />{' '}
                {topUp.requested_by
                  ? t('kitty.topUp.requestedBy', { name: name(topUp.requested_by) })
                  : null}
                {at ? ` · ${formatDateTime(at, formatLocale)}` : ''}
              </p>
              <ul className="flex flex-wrap gap-x-4 gap-y-1 text-sm text-fg-muted">
                {topUp.shares.map((share) => (
                  <li key={share.person.user_id}>
                    {name(share.person)}: <MoneyText money={share.amount} />
                  </li>
                ))}
              </ul>
            </li>
          );
        })}
      </ul>
    </Card>
  );
}
