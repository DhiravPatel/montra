import { ButtonLink } from '@/shared/components/Button';
import { Checkbox } from '@/shared/components/Checkbox';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { Select } from '@/shared/components/Select';
import { TextField } from '@/shared/components/TextField';
import { paths } from '@/shared/config/paths';
import { useT } from '@/shared/i18n/I18nContext';
import { useFriends } from '../api';
import { PERSON_NAME_MAX, type PersonChoice, type PersonErrors, type PersonMode } from '../person';

/**
 * Who the record is with: a friend on Montra (shared: they see it and
 * confirm it, unless kept private) or a typed name (a private record only
 * you see).
 */
export function PersonFields({
  value,
  onChange,
  errors,
  disabled,
}: {
  value: PersonChoice;
  onChange: (next: PersonChoice) => void;
  errors: PersonErrors;
  disabled?: boolean;
}) {
  const t = useT();
  const friends = useFriends();
  const list = (friends.data ?? []).filter((friend) => friend.connection === 'friend');
  return (
    <fieldset className="space-y-4" disabled={disabled}>
      <legend className="text-base font-bold tracking-tight text-fg">
        {t('lendBorrow.form.who')}
      </legend>
      <RadioGroup<PersonMode>
        legend={t('lendBorrow.form.whoKind')}
        hideLegend
        value={value.mode}
        onChange={(mode) => {
          onChange({ ...value, mode });
        }}
        variant="cards"
        options={[
          {
            value: 'friend',
            label: t('lendBorrow.form.friendOption'),
            description: t('lendBorrow.form.friendOptionHelp'),
          },
          {
            value: 'name',
            label: t('lendBorrow.form.nameOption'),
            description: t('lendBorrow.form.nameOptionHelp'),
          },
        ]}
      />
      {value.mode === 'friend' ? (
        <div className="space-y-3">
          {friends.isError ? (
            <p role="alert" className="text-sm text-danger">
              {t('lendBorrow.form.friendsError')}
            </p>
          ) : null}
          {friends.isSuccess && list.length === 0 ? (
            <div className="space-y-2 text-sm text-fg-muted">
              <p>{t('lendBorrow.form.noFriends')}</p>
              <ButtonLink to={paths.friends} variant="secondary" size="sm">
                {t('lendBorrow.form.findFriends')}
              </ButtonLink>
            </div>
          ) : null}
          <Select
            label={t('lendBorrow.form.friend')}
            placeholder={
              friends.isPending ? t('lendBorrow.form.friendsLoading') : t('lendBorrow.form.choose')
            }
            options={list.map((friend) => ({
              value: friend.user_id,
              label: friend.username
                ? `${friend.display_name} (@${friend.username})`
                : friend.display_name,
            }))}
            value={value.friendId}
            error={errors.friend}
            onChange={(event) => {
              onChange({ ...value, friendId: event.target.value });
            }}
          />
          <Checkbox
            label={t('lendBorrow.form.keepPrivate')}
            description={t('lendBorrow.form.keepPrivateHelp')}
            checked={value.keepPrivate}
            onChange={(event) => {
              onChange({ ...value, keepPrivate: event.target.checked });
            }}
          />
        </div>
      ) : (
        <TextField
          label={t('lendBorrow.form.name')}
          help={t('lendBorrow.form.nameHelp')}
          value={value.name}
          maxLength={PERSON_NAME_MAX}
          autoComplete="off"
          error={errors.name}
          onChange={(event) => {
            onChange({ ...value, name: event.target.value });
          }}
        />
      )}
    </fieldset>
  );
}
