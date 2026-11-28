import { Card } from '@/shared/components/Card';
import { MoneyText } from '@/shared/components/MoneyText';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { useI18n } from '@/shared/i18n/I18nContext';
import { usePersonName } from '../person';
import type { KittyDetail } from '../types';

/**
 * Members and their positions. Pledged and contributed amounts come only
 * for the holder, group admins and the member themselves; who has not paid
 * comes only for the holder and admins (others see "3 of 6 have paid").
 */
export function MembersTab({ kitty }: { kitty: KittyDetail }) {
  const { t } = useI18n();
  const name = usePersonName();
  const showPledges = kitty.members.some((member) => member.pledged !== undefined);
  return (
    <div className="space-y-6">
      <Card
        title={t('kitty.members.title')}
        description={t('kitty.paidCount', { paid: kitty.paid_count, count: kitty.pledged_count })}
      >
        <div className="overflow-x-auto">
          <table className="w-full min-w-max border-collapse text-sm">
            <caption className="sr-only">{t('kitty.members.caption')}</caption>
            <thead>
              <tr className="border-b border-line">
                <th
                  scope="col"
                  className="py-2.5 pe-4 text-start text-xs font-bold tracking-[0.08em] text-fg-muted uppercase"
                >
                  {t('kitty.members.person')}
                </th>
                {showPledges ? (
                  <>
                    <th
                      scope="col"
                      className="py-2.5 pe-4 text-end text-xs font-bold tracking-[0.08em] text-fg-muted uppercase last:pe-0"
                    >
                      {t('kitty.members.pledged')}
                    </th>
                    <th
                      scope="col"
                      className="py-2.5 pe-4 text-end text-xs font-bold tracking-[0.08em] text-fg-muted uppercase last:pe-0"
                    >
                      {t('kitty.members.contributed')}
                    </th>
                  </>
                ) : null}
                <th
                  scope="col"
                  className="py-2.5 pe-4 text-end text-xs font-bold tracking-[0.08em] text-fg-muted uppercase last:pe-0"
                >
                  {t('kitty.members.shares')}
                </th>
                <th
                  scope="col"
                  className="py-2.5 pe-4 text-end text-xs font-bold tracking-[0.08em] text-fg-muted uppercase last:pe-0"
                >
                  {t('kitty.members.position')}
                </th>
                <th
                  scope="col"
                  className="py-2.5 pe-4 text-end text-xs font-bold tracking-[0.08em] text-fg-muted uppercase last:pe-0"
                >
                  {t('kitty.members.advances')}
                </th>
                <th
                  scope="col"
                  className="py-2.5 pe-4 text-end text-xs font-bold tracking-[0.08em] text-fg-muted uppercase last:pe-0"
                >
                  {t('kitty.members.net')}
                </th>
              </tr>
            </thead>
            <tbody>
              {kitty.members.map((member) => (
                <tr key={member.person.user_id} className="border-b border-line last:border-b-0">
                  <th scope="row" className="py-3.5 pe-4 text-start font-semibold text-fg">
                    <span className="flex flex-wrap items-center gap-2">
                      {name(member.person)}
                      {member.holder ? (
                        <StatusBadge tone="info" icon="wallet">
                          {t('kitty.holder')}
                        </StatusBadge>
                      ) : null}
                      {member.member_status !== 'active' ? (
                        <StatusBadge tone="neutral">{t('kitty.members.leftGroup')}</StatusBadge>
                      ) : null}
                      {member.paid === true ? (
                        <StatusBadge tone="success" icon="check">
                          {t('kitty.members.paid')}
                        </StatusBadge>
                      ) : null}
                    </span>
                  </th>
                  {showPledges ? (
                    <>
                      <td className="py-3.5 pe-4 text-end">
                        {member.pledged ? <MoneyText money={member.pledged} /> : '—'}
                      </td>
                      <td className="py-3.5 pe-4 text-end">
                        {member.contributed ? <MoneyText money={member.contributed} /> : '—'}
                      </td>
                    </>
                  ) : null}
                  <td className="py-3.5 pe-4 text-end">
                    <MoneyText money={member.shares} />
                  </td>
                  <td className="py-3.5 pe-4 text-end">
                    <MoneyText money={member.position} emphasis="signed" />
                  </td>
                  <td className="py-3.5 pe-4 text-end">
                    <MoneyText money={member.advances} />
                  </td>
                  <td className="py-3.5 text-end font-bold">
                    <MoneyText money={member.net} emphasis="signed" />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        <p className="mt-3 text-sm text-fg-muted">{t('kitty.members.positionHelp')}</p>
      </Card>
      {kitty.not_yet_paid ? (
        <Card title={t('kitty.members.notYetPaid')} description={t('kitty.members.notYetPaidBody')}>
          {kitty.not_yet_paid.length === 0 ? (
            <p className="text-sm text-fg-muted">{t('kitty.members.everyonePaid')}</p>
          ) : (
            <ul className="list-disc space-y-1 ps-5 text-sm text-fg">
              {kitty.not_yet_paid.map((person) => (
                <li key={person.user_id}>{name(person)}</li>
              ))}
            </ul>
          )}
        </Card>
      ) : null}
    </div>
  );
}
