import { Link } from 'react-router';
import { buttonClasses } from '@/shared/components/buttonStyles';
import { Icon } from '@/shared/components/Icon';
import { Menu, MenuContent, MenuItem, MenuTrigger } from '@/shared/components/Menu';
import { useT } from '@/shared/i18n/I18nContext';
import { NEW_KINDS, newKindLabel, newRecordPath } from '../newKinds';

/** New → I lent money / I borrowed money / I lent something / I borrowed something. */
export function NewMenu({ person }: { person?: { userId?: string; name?: string } }) {
  const t = useT();
  return (
    <Menu>
      <MenuTrigger className={buttonClasses('primary', 'md')}>
        <Icon name="plus" className="size-4" />
        {t('lendBorrow.new.menu')}
        <Icon name="chevron-down" className="size-4" />
      </MenuTrigger>
      <MenuContent align="end" label={t('lendBorrow.new.menuLabel')}>
        {NEW_KINDS.map((kind) => (
          <MenuItem key={kind} asChild>
            <Link to={newRecordPath(kind, person)} className="flex items-center gap-2">
              <Icon
                name={kind.endsWith('money') ? 'banknote' : 'shopping-bag'}
                className="size-4"
              />
              {t(newKindLabel[kind])}
            </Link>
          </MenuItem>
        ))}
      </MenuContent>
    </Menu>
  );
}
