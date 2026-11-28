import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { hasErrorCode } from '@/shared/api/errors';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { TextArea } from '@/shared/components/TextArea';
import { ErrorState, LoadingState } from '@/shared/components/states';
import { useToast } from '@/shared/components/toast/ToastContext';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useT } from '@/shared/i18n/I18nContext';
import { afterMapWrite, moneyMapApi, useMoneyMapLetter } from '../api';
import { moneyMapErrorMessage, moneyMapFieldErrors } from '../errors';
import { moneyMapKeys } from '../keys';

function LetterForm({
  letter,
  version,
  onConflictChange,
}: {
  letter: string;
  version: number;
  /** Set when a save was refused as stale (the form starts over with the stored letter). */
  onConflictChange: (message: string | null) => void;
}) {
  const t = useT();
  const toast = useToast();
  const queryClient = useQueryClient();
  const [text, setText] = useState(letter);
  const [fieldError, setFieldError] = useState<string | undefined>();
  const [error, setError] = useState<string | null>(null);
  const save = useMutation({
    mutationFn: () => moneyMapApi.setLetter(text, version),
    onSuccess: (home) => {
      setError(null);
      setFieldError(undefined);
      onConflictChange(null);
      afterMapWrite(queryClient, home);
      toast.show({ tone: 'success', title: t('moneyMap.letter.saved') });
    },
    onError: (failure) => {
      if (hasErrorCode(failure, 'VERSION_CONFLICT')) {
        // Never save over a letter changed elsewhere: reload it and say so.
        onConflictChange(moneyMapErrorMessage(failure, t));
        void queryClient.invalidateQueries({ queryKey: moneyMapKeys.letter() });
        return;
      }
      setFieldError(moneyMapFieldErrors(failure, t).letter);
      setError(moneyMapErrorMessage(failure, t));
    },
  });
  return (
    <form
      noValidate
      className="space-y-4"
      onSubmit={(event) => {
        event.preventDefault();
        save.mutate();
      }}
    >
      <FormAlert message={error} />
      <TextArea
        label={t('moneyMap.letter.label')}
        help={t('moneyMap.entry.secretHint')}
        rows={10}
        maxLength={8000}
        value={text}
        error={fieldError}
        onChange={(event) => {
          setText(event.target.value);
        }}
      />
      <div className="flex justify-end">
        <Button type="submit" loading={save.isPending}>
          {t('moneyMap.letter.save')}
        </Button>
      </div>
    </form>
  );
}

/** The letter to the trusted contacts (checked for secrets like every field). */
export function LetterEditor() {
  const t = useT();
  const letter = useMoneyMapLetter();
  const [conflict, setConflict] = useState<string | null>(null);
  let content;
  if (letter.isPending) content = <LoadingState label={t('moneyMap.letter.loading')} />;
  else if (letter.isError) {
    content = (
      <ErrorState
        title={t('moneyMap.letter.error')}
        error={letter.error}
        retrying={letter.isFetching}
        onRetry={() => {
          void letter.refetch();
        }}
      />
    );
  } else {
    content = (
      <div className="space-y-4">
        <FormAlert tone="warning" message={conflict} />
        <LetterForm
          key={letter.data.version}
          letter={letter.data.letter ?? ''}
          version={letter.data.version}
          onConflictChange={setConflict}
        />
      </div>
    );
  }
  return (
    <Card title={t('moneyMap.letter.title')} description={t('moneyMap.letter.description')}>
      {content}
    </Card>
  );
}
