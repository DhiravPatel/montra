import { useCallback, useEffect, useId, useRef, useState } from 'react';
import { Button } from '@/shared/components/Button';
import { Icon } from '@/shared/components/Icon';
import { formatLocalDateRange } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { cx } from '@/shared/utils/cx';
import { sectionTitle } from '../labels';
import type { RecapSection, YearReviewRecap } from '../types';
import { SectionBody } from './Sections';
import { ShareCard } from './ShareCard';

type Screen = { kind: 'intro' } | { kind: 'section'; section: RecapSection } | { kind: 'outro' };

/** Fields where the arrow keys already mean something. */
function isTextEntry(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) return false;
  return (
    target.isContentEditable ||
    target instanceof HTMLInputElement ||
    target instanceof HTMLSelectElement ||
    target instanceof HTMLTextAreaElement
  );
}

const SWIPE = 60;

/**
 * The story (WAVE3 §8.3): an intro, one screen per visible section in the
 * server's order, and an outro. Previous/Next buttons, the arrow keys and
 * a horizontal swipe move between screens; focus moves to the new screen's
 * heading and a polite live region says "Screen N of M: title". Every
 * screen is real text, so it is its own accessible equivalent.
 */
export function StoryView({
  recap,
  sections,
  period,
  onSummary,
}: {
  recap: YearReviewRecap;
  sections: readonly RecapSection[];
  /** The period in the interface language. */
  period: string;
  onSummary: () => void;
}) {
  const { t, formatLocale } = useI18n();
  const screens: Screen[] = [
    { kind: 'intro' },
    ...sections.map((section): Screen => ({ kind: 'section', section })),
    { kind: 'outro' },
  ];
  const total = screens.length;
  const [index, setIndex] = useState(0);
  const [moved, setMoved] = useState(false);
  const headingRef = useRef<HTMLHeadingElement>(null);
  const storyRef = useRef<HTMLDivElement>(null);
  const headingId = useId();
  const current = Math.min(index, total - 1);
  const screen = screens[current] ?? { kind: 'intro' };

  const go = useCallback(
    (delta: number) => {
      setIndex((value) => Math.max(0, Math.min(total - 1, value + delta)));
      setMoved(true);
    },
    [total],
  );

  // Focus follows the screen (not on first render: the page heading has it).
  useEffect(() => {
    if (moved) headingRef.current?.focus();
  }, [current, moved]);

  // Arrow keys anywhere in the page's main content (except text fields), and swipes on the story.
  useEffect(() => {
    const story = storyRef.current;
    const onKey = (event: KeyboardEvent) => {
      if (event.defaultPrevented || event.altKey || event.ctrlKey || event.metaKey) return;
      if (event.key !== 'ArrowRight' && event.key !== 'ArrowLeft') return;
      const target = event.target;
      if (isTextEntry(target)) return;
      const inPage =
        target === document.body ||
        (target instanceof Element && (target.closest('main') !== null || story?.contains(target)));
      if (!inPage) return;
      event.preventDefault();
      go(event.key === 'ArrowRight' ? 1 : -1);
    };
    let start: { x: number; y: number; id: number } | null = null;
    const onDown = (event: PointerEvent) => {
      start = { x: event.clientX, y: event.clientY, id: event.pointerId };
    };
    const onUp = (event: PointerEvent) => {
      if (start?.id !== event.pointerId) return;
      const dx = event.clientX - start.x;
      const dy = event.clientY - start.y;
      start = null;
      if (Math.abs(dx) < SWIPE || Math.abs(dx) < Math.abs(dy) * 1.5) return;
      go(dx < 0 ? 1 : -1);
    };
    const onCancel = () => {
      start = null;
    };
    document.addEventListener('keydown', onKey);
    story?.addEventListener('pointerdown', onDown);
    story?.addEventListener('pointerup', onUp);
    story?.addEventListener('pointercancel', onCancel);
    return () => {
      document.removeEventListener('keydown', onKey);
      story?.removeEventListener('pointerdown', onDown);
      story?.removeEventListener('pointerup', onUp);
      story?.removeEventListener('pointercancel', onCancel);
    };
  }, [go]);

  const titleOf = (item: Screen): string => {
    if (item.kind === 'intro') return t('yearInReview.intro.title', { period });
    if (item.kind === 'outro') return t('yearInReview.outro.title', { period });
    return t(sectionTitle[item.section]);
  };
  const title = titleOf(screen);
  const position = { current: current + 1, total };

  return (
    <div className="space-y-4">
      <div
        ref={storyRef}
        className={cx(
          'touch-pan-y rounded-2xl p-5 sm:p-8',
          // The opening screen is the recap's cover: the hero surface.
          screen.kind === 'intro' ? 'hero-surface' : 'border border-line bg-surface shadow-card',
        )}
      >
        <section aria-labelledby={headingId} className="min-h-72 space-y-5">
          <p className="text-xs font-bold tracking-[0.08em] text-fg-muted uppercase">
            {t('yearInReview.story.position', position)}
          </p>
          <h2
            id={headingId}
            ref={headingRef}
            tabIndex={-1}
            className="text-2xl font-extrabold tracking-tight text-fg outline-none focus-visible:ring-2 focus-visible:ring-accent sm:text-4xl"
          >
            {title}
          </h2>
          {screen.kind === 'intro' ? (
            <div className="space-y-3 text-fg">
              <p className="text-lg">{t('yearInReview.intro.body', { period })}</p>
              <p className="text-fg-muted">
                {formatLocalDateRange(recap.period.from, recap.period.to, formatLocale)}
              </p>
              {recap.period.complete ? null : (
                <p className="font-semibold">{t('yearInReview.intro.soFar')}</p>
              )}
              <p className="text-sm text-fg-muted">{t('yearInReview.story.keys')}</p>
            </div>
          ) : null}
          {screen.kind === 'section' ? (
            <SectionBody section={screen.section} recap={recap} />
          ) : null}
          {screen.kind === 'outro' ? (
            <div className="space-y-4">
              <p className="text-lg text-fg">{t('yearInReview.outro.body')}</p>
              <ShareCard recap={recap} period={period} titleAs="h3" />
              <Button variant="secondary" onClick={onSummary}>
                {t('yearInReview.outro.summary')}
              </Button>
            </div>
          ) : null}
        </section>
      </div>
      <nav
        aria-label={t('yearInReview.story.label')}
        className="flex items-center justify-between gap-3"
      >
        <Button
          variant="secondary"
          disabled={current === 0}
          onClick={() => {
            go(-1);
          }}
        >
          <Icon name="chevron-left" className="size-4" />
          {t('yearInReview.story.previous')}
        </Button>
        <Button
          disabled={current === total - 1}
          onClick={() => {
            go(1);
          }}
        >
          {t('yearInReview.story.next')}
          <Icon name="chevron-right" className="size-4" />
        </Button>
      </nav>
      <p role="status" className="sr-only">
        {moved ? t('yearInReview.story.announce', { ...position, title }) : ''}
      </p>
    </div>
  );
}
