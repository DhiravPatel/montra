import { useState } from 'react';
import { useNavigate } from 'react-router';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Icon } from '@/shared/components/Icon';
import { useToast } from '@/shared/components/toast/ToastContext';
import { paths, thinkTwiceDecidePath, thinkTwiceEditPath } from '@/shared/config/paths';
import { useT } from '@/shared/i18n/I18nContext';
import { thinkTwiceApi } from '../api';
import { thinkTwiceErrorMessage } from '../errors';
import { useItemMutation } from '../hooks';
import type { WishlistItemDetail } from '../types';
import { BuyAction } from './BuyAction';
import { ChangeWaitDialog } from './ChangeWaitDialog';

/** Actions on an open item: decide, buy now anyway, change the wait, edit, remove. */
export function ManageCard({ item }: { item: WishlistItemDetail }) {
  const t = useT();
  const toast = useToast();
  const navigate = useNavigate();
  const [changingWait, setChangingWait] = useState(false);
  const [removing, setRemoving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const remove = useItemMutation(item.id, () => thinkTwiceApi.remove(item.id, item.version));
  const ready = item.status === 'ready_to_decide';

  return (
    <Card title={t('thinkTwice.manage.title')}>
      <div className="flex flex-col gap-3">
        {ready ? (
          <ButtonLink to={thinkTwiceDecidePath(item.id)}>
            <Icon name="flag" className="size-4" />
            {t('thinkTwice.manage.decide')}
          </ButtonLink>
        ) : (
          <BuyAction item={item} label={t('thinkTwice.manage.buyNow')} variant="secondary" />
        )}
        <Button
          variant="secondary"
          onClick={() => {
            setChangingWait(true);
          }}
        >
          <Icon name="clock" className="size-4" />
          {ready ? t('thinkTwice.manage.waitLonger') : t('thinkTwice.manage.changeWait')}
        </Button>
        <ButtonLink to={thinkTwiceEditPath(item.id)} variant="secondary">
          <Icon name="pencil" className="size-4" />
          {t('thinkTwice.manage.edit')}
        </ButtonLink>
        <Button
          variant="ghost"
          onClick={() => {
            setError(null);
            setRemoving(true);
          }}
        >
          <Icon name="trash" className="size-4" />
          {t('thinkTwice.manage.remove')}
        </Button>
      </div>
      <ChangeWaitDialog
        item={item}
        open={changingWait}
        onOpenChange={setChangingWait}
        title={ready ? t('thinkTwice.manage.waitLonger') : t('thinkTwice.manage.changeWait')}
      />
      <ConfirmDialog
        open={removing}
        onOpenChange={setRemoving}
        title={t('thinkTwice.remove.title')}
        description={t('thinkTwice.remove.body')}
        confirmLabel={t('thinkTwice.remove.confirm')}
        pending={remove.isPending}
        error={error}
        onConfirm={() => {
          if (remove.isPending) return;
          setError(null);
          remove.mutate(undefined, {
            onSuccess: () => {
              toast.show({ tone: 'success', title: t('thinkTwice.remove.done') });
              setRemoving(false);
              void navigate(paths.thinkTwice);
            },
            onError: (failure) => {
              setError(thinkTwiceErrorMessage(failure, t));
            },
          });
        }}
      />
    </Card>
  );
}
