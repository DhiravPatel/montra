import { Card } from '@/shared/components/Card';
import { useT } from '@/shared/i18n/I18nContext';
import { sectionTitle } from '../labels';
import type { RecapSection, YearReviewRecap } from '../types';
import { SectionBody } from './Sections';
import { ShareCard } from './ShareCard';

/** Every visible section on one page, in the server's order, then the share card. */
export function SummaryView({
  recap,
  sections,
  period,
}: {
  recap: YearReviewRecap;
  sections: readonly RecapSection[];
  period: string;
}) {
  const t = useT();
  return (
    <div className="space-y-6">
      <div className="grid gap-6 lg:grid-cols-2">
        {sections.map((section) => (
          <Card key={section} title={t(sectionTitle[section])}>
            <SectionBody section={section} recap={recap} />
          </Card>
        ))}
      </div>
      <ShareCard recap={recap} period={period} />
    </div>
  );
}
