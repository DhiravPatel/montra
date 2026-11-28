import { useNavigate, useParams } from 'react-router';
import { useQueryClient } from '@tanstack/react-query';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { Card } from '@/shared/components/Card';
import { EmptyState } from '@/shared/components/states';
import { useToast } from '@/shared/components/toast/ToastContext';
import { groupKittiesPath, kittyPath } from '@/shared/config/paths';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useT } from '@/shared/i18n/I18nContext';
import { afterKittyWrite } from '../api';
import { KittyCreateForm } from '../components/KittyCreateForm';
import { KittyFrame } from '../components/KittyFrame';
import { canStartKitty } from '../group';

/** Start a kitty in a group (spec §1.6 A). */
export function KittyCreatePage() {
  const t = useT();
  useDocumentTitle(t('kitty.create.title'));
  const { groupId = '' } = useParams();
  const me = useCurrentUser();
  const navigate = useNavigate();
  const toast = useToast();
  const queryClient = useQueryClient();
  return (
    <KittyFrame
      groupId={groupId}
      title={t('kitty.create.title')}
      back={{ to: groupKittiesPath(groupId), label: t('kitty.backToList') }}
    >
      {(group) =>
        canStartKitty(group) ? (
          <Card>
            <KittyCreateForm
              group={group}
              meId={me.id}
              cancelTo={groupKittiesPath(group.id)}
              onCreated={(kitty) => {
                afterKittyWrite(queryClient, kitty);
                toast.show({ tone: 'success', title: t('kitty.create.done') });
                void navigate(kittyPath(group.id, kitty.id));
              }}
            />
          </Card>
        ) : (
          <EmptyState
            titleAs="h2"
            icon="lock"
            title={t('kitty.create.notAllowed')}
            description={t('kitty.create.notAllowedBody')}
          />
        )
      }
    </KittyFrame>
  );
}
