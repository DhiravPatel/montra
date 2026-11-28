import { TextArea } from '@/shared/components/TextArea';
import { useT } from '@/shared/i18n/I18nContext';
import { NOTE_MAX } from '../types';

interface NoteFieldProps {
  value: string;
  onChange: (value: string) => void;
  error?: string | undefined;
  disabled?: boolean;
}

/** The optional private note (at most 1000 characters). */
export function NoteField({ value, onChange, error, disabled = false }: NoteFieldProps) {
  const t = useT();
  // Code points, as the server counts the 1000-character limit.
  const length = Array.from(value).length;
  return (
    <TextArea
      label={t('weeklyReview.note.label')}
      optional
      rows={4}
      value={value}
      disabled={disabled}
      maxLength={NOTE_MAX}
      error={error}
      help={t('weeklyReview.note.help', { count: length, max: NOTE_MAX })}
      onChange={(event) => {
        onChange(event.target.value);
      }}
    />
  );
}
