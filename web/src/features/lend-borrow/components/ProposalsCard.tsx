import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Icon } from '@/shared/components/Icon';
import { StatusBadge } from '@/shared/components/StatusBadge';
import type { Tone } from '@/shared/components/tones';
import { FormAlert } from '@/shared/forms/FormAlert';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useI18n } from '@/shared/i18n/I18nContext';
import type { MessageKey } from '@/shared/i18n/types';
import { lendBorrowApi } from '../api';
import { formatRate } from '../interest';
import type { IouDetail, IouProposal } from '../types';
import { useIouAction } from '../useRecordAction';
import { usePersonName } from '../usePersonName';

const statusLook: Readonly<Record<IouProposal['status'], { label: MessageKey; tone: Tone }>> = {
  pending: { label: 'lendBorrow.proposal.pending', tone: 'info' },
  accepted: { label: 'lendBorrow.proposal.accepted', tone: 'success' },
  rejected: { label: 'lendBorrow.proposal.rejected', tone: 'neutral' },
  withdrawn: { label: 'lendBorrow.proposal.withdrawn', tone: 'neutral' },
};

type Answer = 'accept' | 'reject' | 'withdraw';

const done: Readonly<Record<Answer, MessageKey>> = {
  accept: 'lendBorrow.proposal.doneAccept',
  reject: 'lendBorrow.proposal.doneReject',
  withdraw: 'lendBorrow.proposal.doneWithdraw',
};

/** The changes a proposal makes, one line each. */
function useChangeLines() {
  const { t, formatLocale } = useI18n();
  const formatMoney = useFormatMoney();
  return (proposal: IouProposal): string[] => {
    const c = proposal.changes;
    const lines: string[] = [];
    if (c.amount) lines.push(t('lendBorrow.proposal.amount', { amount: formatMoney(c.amount) }));
    if (c.given_on) {
      lines.push(
        t('lendBorrow.proposal.givenOn', { date: formatLocalDate(c.given_on, formatLocale) }),
      );
    }
    if (c.clear_promise_date) lines.push(t('lendBorrow.proposal.clearPromise'));
    else if (c.promise_date) {
      lines.push(
        t('lendBorrow.proposal.promise', { date: formatLocalDate(c.promise_date, formatLocale) }),
      );
    }
    if (c.clear_interest) lines.push(t('lendBorrow.proposal.clearInterest'));
    else if (c.interest_rate_bp !== undefined) {
      lines.push(
        t('lendBorrow.proposal.interest', { rate: formatRate(c.interest_rate_bp, formatLocale) }),
      );
    }
    if (c.clear_shared_terms) lines.push(t('lendBorrow.proposal.clearTerms'));
    else if (c.shared_terms) lines.push(t('lendBorrow.proposal.terms', { terms: c.shared_terms }));
    return lines;
  };
}

/** Suggested changes to a confirmed shared loan: accept, reject or withdraw (spec §2.6). */
export function ProposalsCard({ iou }: { iou: IouDetail }) {
  const { t } = useI18n();
  const name = usePersonName();
  const lines = useChangeLines();
  const action = useIouAction(
    iou.id,
    (input: { proposal: IouProposal; answer: Answer }) =>
      lendBorrowApi.answerProposal(iou.id, input.proposal.id, input.answer, iou.version),
    (result) => {
      const last = result.timeline.at(-1)?.kind;
      return last === 'change_accepted'
        ? done.accept
        : last === 'change_withdrawn'
          ? done.withdraw
          : done.reject;
    },
  );
  if (iou.proposals.length === 0) return null;
  return (
    <Card title={t('lendBorrow.proposal.title')}>
      <div className="space-y-3">
        <FormAlert message={action.error} />
        <ul className="divide-y divide-line">
          {iou.proposals.map((proposal) => {
            const look = statusLook[proposal.status];
            const open = proposal.status === 'pending' && !iou.read_only;
            return (
              <li key={proposal.id} className="space-y-2 py-3.5 first:pt-0 last:pb-0">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <p className="font-semibold text-fg">
                    {proposal.proposed_by_me
                      ? t('lendBorrow.proposal.byYou')
                      : t('lendBorrow.proposal.byThem', { name: name(iou.person) })}
                  </p>
                  <StatusBadge tone={look.tone}>{t(look.label)}</StatusBadge>
                </div>
                <ul className="list-disc space-y-1 ps-5 text-sm text-fg">
                  {lines(proposal).map((line) => (
                    <li key={line} className="break-words">
                      {line}
                    </li>
                  ))}
                </ul>
                {proposal.message ? (
                  <p className="text-sm break-words text-fg-muted">
                    {t('lendBorrow.proposal.message', { message: proposal.message })}
                  </p>
                ) : null}
                {open ? (
                  <div className="flex flex-wrap gap-2">
                    {proposal.proposed_by_me ? (
                      <Button
                        size="sm"
                        variant="secondary"
                        loading={action.pending}
                        onClick={() => {
                          action.run({ proposal, answer: 'withdraw' });
                        }}
                      >
                        <Icon name="undo" className="size-4" />
                        {t('lendBorrow.proposal.withdraw')}
                      </Button>
                    ) : (
                      <>
                        <Button
                          size="sm"
                          loading={action.pending}
                          onClick={() => {
                            action.run({ proposal, answer: 'accept' });
                          }}
                        >
                          <Icon name="check" className="size-4" />
                          {t('lendBorrow.proposal.accept')}
                        </Button>
                        <Button
                          size="sm"
                          variant="secondary"
                          disabled={action.pending}
                          onClick={() => {
                            action.run({ proposal, answer: 'reject' });
                          }}
                        >
                          <Icon name="x" className="size-4" />
                          {t('lendBorrow.proposal.reject')}
                        </Button>
                      </>
                    )}
                  </div>
                ) : null}
              </li>
            );
          })}
        </ul>
      </div>
    </Card>
  );
}
