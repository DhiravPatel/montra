import { useNavigate } from 'react-router';
import { Alert } from '@/shared/components/Alert';
import { Select } from '@/shared/components/Select';
import { paths, withQuery } from '@/shared/config/paths';
import { useT } from '@/shared/i18n/I18nContext';
import { useRegisterParam, useRegisters } from '../api';

/**
 * Which register is open: your own, or the one you co-edit (?register=).
 * Shown only when there is a choice; a co-edited register is named as such.
 */
export function RegisterBar() {
  const t = useT();
  const navigate = useNavigate();
  const register = useRegisterParam();
  const registers = useRegisters();
  const list = registers.data ?? [];
  const own = list.find((r) => r.role === 'owner');
  const shared = list.filter((r) => r.role === 'co_editor');
  const current = list.find((r) => r.id === register);
  const ownerName = (name: string | undefined) => name ?? t('gifts.register.someone');
  return (
    <div className="mb-4 space-y-3">
      {current?.role === 'co_editor' ? (
        <Alert
          tone="info"
          title={t('gifts.register.coEditing', { name: ownerName(current.owner.display_name) })}
        >
          {t('gifts.register.coEditingBody')}
        </Alert>
      ) : null}
      {shared.length > 0 && own ? (
        <Select
          label={t('gifts.register.switch')}
          value={current?.role === 'co_editor' ? current.id : ''}
          options={[
            { value: '', label: t('gifts.register.mine') },
            ...shared.map((r) => ({
              value: r.id,
              label: t('gifts.register.theirs', { name: ownerName(r.owner.display_name) }),
            })),
          ]}
          onChange={(event) => {
            void navigate(withQuery(paths.gifts, { register: event.target.value }));
          }}
          className="max-w-sm"
        />
      ) : null}
    </div>
  );
}
