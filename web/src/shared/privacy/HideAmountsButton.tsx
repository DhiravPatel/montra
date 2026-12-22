import { useSyncExternalStore } from 'react';
import { IconButton } from '@/shared/components/IconButton';
import { useT } from '@/shared/i18n/I18nContext';
import { amountsHidden, setAmountsHidden, subscribeAmountsHidden } from './amountsHidden';

/** Toggles "Hide amounts" on this device (a pressed button, not color alone). */
export function HideAmountsButton() {
  const t = useT();
  const hidden = useSyncExternalStore(subscribeAmountsHidden, amountsHidden, amountsHidden);
  return (
    <IconButton
      icon={hidden ? 'eye-off' : 'eye'}
      label={t('amounts.hide')}
      aria-pressed={hidden}
      title={hidden ? t('amounts.hiddenHint') : t('amounts.hide')}
      onClick={() => {
        setAmountsHidden(!hidden);
      }}
    />
  );
}
