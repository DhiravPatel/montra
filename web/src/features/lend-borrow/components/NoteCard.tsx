import { useState } from 'react';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Icon } from '@/shared/components/Icon';
import { TextArea } from '@/shared/components/TextArea';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useT } from '@/shared/i18n/I18nContext';

const NOTE_MAX = 2000;

/** Your private note on a record: never shown to the other person, free to edit at any time. */
export function NoteCard({
  note,
  onSave,
  pending,
  error,
}: {
  note: string | undefined;
  onSave: (body: string) => void;
  pending: boolean;
  error: string | null;
}) {
  const t = useT();
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState(note ?? '');
  return (
    <Card title={t('lendBorrow.note.title')} description={t('lendBorrow.note.onlyYou')}>
      <div className="space-y-3">
        <FormAlert message={error} />
        {editing ? (
          <form
            className="space-y-3"
            onSubmit={(event) => {
              event.preventDefault();
              onSave(draft.trim());
              setEditing(false);
            }}
          >
            <TextArea
              label={t('lendBorrow.note.label')}
              maxLength={NOTE_MAX}
              value={draft}
              onChange={(event) => {
                setDraft(event.target.value);
              }}
            />
            <div className="flex flex-wrap gap-2">
              <Button type="submit" size="sm" loading={pending}>
                {t('lendBorrow.note.save')}
              </Button>
              <Button
                variant="secondary"
                size="sm"
                onClick={() => {
                  setDraft(note ?? '');
                  setEditing(false);
                }}
              >
                {t('common.cancel')}
              </Button>
            </div>
          </form>
        ) : (
          <>
            {note ? (
              <p className="whitespace-pre-wrap break-words text-fg">{note}</p>
            ) : (
              <p className="text-fg-muted">{t('lendBorrow.note.empty')}</p>
            )}
            <div className="flex flex-wrap gap-2">
              <Button
                variant="secondary"
                size="sm"
                loading={pending}
                onClick={() => {
                  setDraft(note ?? '');
                  setEditing(true);
                }}
              >
                <Icon name="pencil" className="size-4" />
                {note ? t('lendBorrow.note.edit') : t('lendBorrow.note.add')}
              </Button>
              {note ? (
                <Button
                  variant="ghost"
                  size="sm"
                  disabled={pending}
                  onClick={() => {
                    onSave('');
                  }}
                >
                  <Icon name="trash" className="size-4" />
                  {t('lendBorrow.note.remove')}
                </Button>
              ) : null}
            </div>
          </>
        )}
      </div>
    </Card>
  );
}
