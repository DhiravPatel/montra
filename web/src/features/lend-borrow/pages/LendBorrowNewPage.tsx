import { useSearchParams } from 'react-router';
import { Icon } from '@/shared/components/Icon';
import { PageHeader } from '@/shared/components/PageHeader';
import { TextLink } from '@/shared/components/TextLink';
import { paths } from '@/shared/config/paths';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useT } from '@/shared/i18n/I18nContext';
import type { MessageKey } from '@/shared/i18n/types';
import { MoneyCreateForm } from '../components/MoneyCreateForm';
import type { PersonChoice } from '../person';
import { ThingCreateForm } from '../components/ThingCreateForm';
import { isMoneyKind, isNewKind, kindDirection, type NewKind, newKindLabel } from '../newKinds';

const descriptions: Readonly<Record<NewKind, MessageKey>> = {
  lent_money: 'lendBorrow.new.lent_moneyHelp',
  borrowed_money: 'lendBorrow.new.borrowed_moneyHelp',
  lent_thing: 'lendBorrow.new.lent_thingHelp',
  borrowed_thing: 'lendBorrow.new.borrowed_thingHelp',
};

/** New record: money or a thing, lent or borrowed (`?type=`), optionally for a known person. */
export function LendBorrowNewPage() {
  const t = useT();
  const [searchParams] = useSearchParams();
  const requested = searchParams.get('type');
  const kind: NewKind = isNewKind(requested) ? requested : 'lent_money';
  useDocumentTitle(t(newKindLabel[kind]));
  const friend = searchParams.get('friend') ?? '';
  const name = searchParams.get('name') ?? '';
  const initialPerson: PersonChoice = {
    mode: friend || !name ? 'friend' : 'name',
    friendId: friend,
    name,
    keepPrivate: false,
  };
  const direction = kindDirection(kind);
  return (
    <>
      <p className="mb-2">
        <TextLink to={paths.lendBorrow}>
          <Icon name="arrow-left" className="me-1 inline size-4" />
          {t('lendBorrow.backHome')}
        </TextLink>
      </p>
      <PageHeader title={t(newKindLabel[kind])} description={t(descriptions[kind])} />
      {isMoneyKind(kind) ? (
        <MoneyCreateForm key={kind} direction={direction} initialPerson={initialPerson} />
      ) : (
        <ThingCreateForm key={kind} direction={direction} initialPerson={initialPerson} />
      )}
    </>
  );
}
