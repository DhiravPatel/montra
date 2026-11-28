import { ButtonLink } from '@/shared/components/Button';
import { Dialog } from '@/shared/components/Dialog';
import { Icon } from '@/shared/components/Icon';
import { useT } from '@/shared/i18n/I18nContext';
import { editTemplatePath, fullFormPath, problemKey } from '../labels';
import type { QuickAddTemplate } from '../types';

interface NeedsFixingDialogProps {
  template: QuickAddTemplate | null;
  onOpenChange: (open: boolean) => void;
}

/**
 * A template that points at something archived or deleted cannot record in
 * one tap (W4 §3 R2): say what is wrong, offer to fix it, and still open the
 * full form with the valid parts.
 */
export function NeedsFixingDialog({ template, onOpenChange }: NeedsFixingDialogProps) {
  const t = useT();
  if (!template) return null;
  return (
    <Dialog
      open
      onOpenChange={onOpenChange}
      title={t('quickAdd.fix.title', { name: template.name })}
      description={t('quickAdd.fix.description')}
      size="sm"
    >
      <ul className="mb-5 space-y-2 text-sm text-fg">
        {template.problems.map((problem) => (
          <li key={`${problem.field}-${problem.code}`} className="flex items-start gap-2">
            <Icon name="alert-triangle" className="mt-0.5 size-4 shrink-0 text-warning" />
            <span>{t(problemKey(problem))}</span>
          </li>
        ))}
      </ul>
      <div className="flex flex-wrap gap-3">
        <ButtonLink to={editTemplatePath(template.id)}>{t('quickAdd.fix.edit')}</ButtonLink>
        <ButtonLink to={fullFormPath(template)} variant="secondary">
          {t('quickAdd.openFullForm')}
        </ButtonLink>
      </div>
    </Dialog>
  );
}
