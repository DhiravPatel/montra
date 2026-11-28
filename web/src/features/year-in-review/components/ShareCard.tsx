import { useEffect, useId, useMemo, useRef, useState } from 'react';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Checkbox } from '@/shared/components/Checkbox';
import { Icon } from '@/shared/components/Icon';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useI18n } from '@/shared/i18n/I18nContext';
import { cx } from '@/shared/utils/cx';
import { cardLines, drawShareCard, shareCardText } from '../shareCard';
import type { YearReviewRecap } from '../types';

/** Whether this browser can share an image file (the Share button is hidden otherwise). */
function canShareFiles(): boolean {
  if (!('share' in navigator) || !('canShare' in navigator)) return false;
  try {
    const probe = new File([new Blob()], 'card.png', { type: 'image/png' });
    return navigator.canShare({ files: [probe] });
  } catch {
    return false;
  }
}

/** Whether this browser can draw on a canvas (otherwise only the text is offered). */
function canDraw(): boolean {
  try {
    return document.createElement('canvas').getContext('2d') !== null;
  } catch {
    return false;
  }
}

function canvasBlob(canvas: HTMLCanvasElement): Promise<Blob | null> {
  return new Promise((resolve) => {
    try {
      canvas.toBlob(resolve, 'image/png');
    } catch {
      resolve(null);
    }
  });
}

/** Saves a blob made on this device through a temporary object URL (nothing leaves the device). */
function saveBlob(blob: Blob, filename: string): void {
  const url = URL.createObjectURL(blob);
  const anchor = document.createElement('a');
  anchor.href = url;
  anchor.download = filename;
  anchor.rel = 'noopener';
  document.body.append(anchor);
  anchor.click();
  anchor.remove();
  window.setTimeout(() => {
    URL.revokeObjectURL(url);
  }, 0);
}

/**
 * The share card (WAVE3 §8.3): an image drawn on this device with
 * <canvas>; nothing is uploaded. It says counts and percentages only,
 * unless the person turns amounts on for this card (not saved). The list
 * under the image is its text equivalent: exactly the lines drawn.
 */
export function ShareCard({
  recap,
  period,
  titleAs: Title = 'h2',
}: {
  recap: YearReviewRecap;
  /** The period in the interface language. */
  period: string;
  titleAs?: 'h2' | 'h3';
}) {
  const { t, formatLocale } = useI18n();
  const money = useFormatMoney();
  const canvasRef = useRef<HTMLCanvasElement>(null);
  const titleId = useId();
  const textId = useId();
  const [made, setMade] = useState(false);
  const [drawable, setDrawable] = useState(true);
  const [showAmounts, setShowAmounts] = useState(false);
  const [problem, setProblem] = useState<string | null>(null);
  const [shareable] = useState(canShareFiles);
  const card = useMemo(
    () => shareCardText(recap, period, { showAmounts }, t, formatLocale, money),
    [recap, period, showAmounts, t, formatLocale, money],
  );
  const lines = cardLines(card);
  const TextTitle = Title === 'h2' ? 'h3' : 'h4';

  useEffect(() => {
    const canvas = canvasRef.current;
    if (!made || !drawable || !canvas) return;
    drawShareCard(canvas, card);
  }, [made, drawable, card]);

  const filename = `montra-${recap.period.key}.png`;

  const download = async () => {
    setProblem(null);
    const canvas = canvasRef.current;
    const blob = canvas ? await canvasBlob(canvas) : null;
    if (!blob) {
      setProblem(t('yearInReview.share.failed'));
      return;
    }
    saveBlob(blob, filename);
  };

  const share = async () => {
    setProblem(null);
    const canvas = canvasRef.current;
    const blob = canvas ? await canvasBlob(canvas) : null;
    if (!blob) {
      setProblem(t('yearInReview.share.failed'));
      return;
    }
    const file = new File([blob], filename, { type: 'image/png' });
    if (!navigator.canShare({ files: [file] })) {
      setProblem(t('yearInReview.share.failed'));
      return;
    }
    try {
      await navigator.share({ files: [file], title: card.heading });
    } catch (error) {
      // Closing the share sheet is not a failure.
      if (!(error instanceof DOMException && error.name === 'AbortError')) {
        setProblem(t('yearInReview.share.failed'));
      }
    }
  };

  return (
    <section
      aria-labelledby={titleId}
      className={cx(
        'space-y-4',
        // Nested in the story's last screen it is a tile; on the page it is a card.
        Title === 'h3'
          ? 'rounded-lg bg-surface-muted p-4 sm:p-5'
          : 'rounded-2xl border border-line bg-surface p-5 shadow-card sm:p-6',
      )}
    >
      <div className="space-y-1">
        <Title id={titleId} className="text-lg font-bold tracking-tight text-fg">
          {t('yearInReview.share.title')}
        </Title>
        <p className="text-sm text-fg-muted">{t('yearInReview.share.description')}</p>
      </div>
      {made ? (
        <div className="space-y-4">
          <Checkbox
            label={t('yearInReview.share.showAmounts')}
            description={t('yearInReview.share.showAmountsHelp')}
            checked={showAmounts}
            onChange={(event) => {
              setShowAmounts(event.target.checked);
            }}
          />
          {drawable ? (
            <div role="img" aria-label={t('yearInReview.share.image')} aria-describedby={textId}>
              <canvas
                ref={canvasRef}
                aria-hidden="true"
                className="h-auto w-full max-w-sm rounded-lg border border-line"
              />
            </div>
          ) : (
            <Alert tone="warning">{t('yearInReview.share.unsupported')}</Alert>
          )}
          <div>
            <TextTitle className="text-sm font-semibold text-fg">
              {t('yearInReview.share.textTitle')}
            </TextTitle>
            <ul id={textId} className="mt-1 list-disc space-y-0.5 ps-5 text-sm text-fg">
              {lines.map((line, index) => (
                <li key={`${String(index)}-${line}`}>{line}</li>
              ))}
            </ul>
          </div>
          {problem ? (
            <Alert tone="danger" live="assertive">
              {problem}
            </Alert>
          ) : null}
          {drawable ? (
            <div className="flex flex-wrap gap-3">
              <Button
                variant="secondary"
                onClick={() => {
                  void download();
                }}
              >
                <Icon name="download" className="size-4" />
                {t('yearInReview.share.download')}
              </Button>
              {shareable ? (
                <Button
                  variant="secondary"
                  onClick={() => {
                    void share();
                  }}
                >
                  <Icon name="share" className="size-4" />
                  {t('yearInReview.share.share')}
                </Button>
              ) : null}
            </div>
          ) : null}
        </div>
      ) : (
        <Button
          variant="secondary"
          onClick={() => {
            setDrawable(canDraw());
            setMade(true);
          }}
        >
          <Icon name="image" className="size-4" />
          {t('yearInReview.share.make')}
        </Button>
      )}
    </section>
  );
}
