import { useEffect, useRef } from 'react';
import { useT } from '@/shared/i18n/I18nContext';
import { cx } from '@/shared/utils/cx';
import { bill } from './figures';
import { prefersReducedMotion, supportsScrollTimeline, vars } from './motion';

const STRIPS = 4;

/**
 * The clip polygon of strip `index` of `count`: a vertical slice of the
 * receipt with jagged tear edges on both sides and the torn top and
 * bottom. Deterministic (a fixed jitter pattern), so renders are stable.
 */
function stripPolygon(index: number, count: number): string {
  const width = 100 / count;
  const left = index * width;
  const right = left + width;
  const jitter = [0, 1.1, -0.9, 0.7, -1.2, 0.9, -0.6, 1.0, -1.1, 0.5, -0.8, 0];
  const edge = (x: number, down: boolean, phase: number) => {
    const points: string[] = [];
    const steps = jitter.length - 1;
    for (let i = 0; i <= steps; i += 1) {
      const y = down ? (i / steps) * 100 : 100 - (i / steps) * 100;
      const j = jitter[(i + phase) % jitter.length] ?? 0;
      points.push(`${(x + j).toFixed(2)}% ${y.toFixed(2)}%`);
    }
    return points;
  };
  const teeth = (y: number, forward: boolean) => {
    const points: string[] = [];
    const n = 5;
    for (let i = 0; i <= n; i += 1) {
      const x = forward ? left + (i / n) * width : right - (i / n) * width;
      const dy = i % 2 === 0 ? 0 : y === 0 ? 1.2 : -1.2;
      points.push(`${x.toFixed(2)}% ${(y + dy).toFixed(2)}%`);
    }
    return points;
  };
  // Outer edges of the receipt stay straight; inner edges are torn.
  const leftEdge = index === 0 ? [`0% 100%`, `0% 0%`] : edge(left, false, index);
  const rightEdge = index === count - 1 ? [`100% 0%`, `100% 100%`] : edge(right, true, index + 1);
  return `polygon(${[...teeth(0, true), ...rightEdge, ...teeth(100, false), ...leftEdge].join(', ')})`;
}

const polygons = Array.from({ length: STRIPS }, (_, index) => stripPolygon(index, STRIPS));

/** The thermal-paper bill (rendered once per strip, each strip clipped to its quarter). */
function Receipt() {
  const t = useT();
  return (
    <div className="ld-bill ld-money">
      <p className="ld-bill-place">{t('landing.split.place')}</p>
      <p className="ld-bill-meta">{t('landing.split.address')}</p>
      <p className="ld-bill-meta">{t('landing.split.gstin')}</p>
      <div className="ld-bill-rule" />
      <p className="ld-bill-meta ld-bill-meta--row">
        <span>{t('landing.split.billNo')}</span>
        <span>{t('landing.split.date')}</span>
      </p>
      <p className="ld-bill-meta">{t('landing.split.covers')}</p>
      <div className="ld-bill-rule" />
      <p className="ld-bill-cols ld-bill-cols--head">
        <span>{t('landing.split.col.item')}</span>
        <span>{t('landing.split.col.qty')}</span>
        <span>{t('landing.split.col.rate')}</span>
        <span>{t('landing.split.col.amount')}</span>
      </p>
      {bill.lines.map((line) => (
        <p key={line.id} className="ld-bill-cols">
          <span>{t(`landing.split.line.${line.id}`)}</span>
          <span>{line.qty}</span>
          <span>{line.rate}</span>
          <span>{line.amount}</span>
        </p>
      ))}
      <div className="ld-bill-rule" />
      {[
        ['landing.split.subtotal', bill.subtotal],
        ['landing.split.cgst', bill.cgst],
        ['landing.split.sgst', bill.sgst],
        ['landing.split.service', bill.service],
      ].map(([key, value]) => (
        <p key={key} className="ld-bill-row">
          <span>{t(key as 'landing.split.subtotal')}</span>
          <span className="ld-leader" />
          <span>{value}</span>
        </p>
      ))}
      <div className="ld-bill-rule" />
      <p className="ld-bill-row ld-bill-total">
        <span>{t('landing.split.total')}</span>
        <span className="ld-leader" />
        <span>₹{bill.total}</span>
      </p>
      <div className="ld-bill-rule" />
      <p className="ld-bill-thanks">{t('landing.split.thanks')}</p>
      <div className="ld-bill-barcode" />
      <p className="ld-bill-meta">{t('landing.split.table')}</p>
    </div>
  );
}

/**
 * Without CSS scroll-driven animations, scrub the (paused) keyframes with
 * `--p`, the scroll progress through the pinned track, set on scroll
 * events (throttled, no rAF loop). Under reduced motion nothing runs: the
 * stylesheet shows the final state.
 */
function useScrollScrub(track: React.RefObject<HTMLElement | null>) {
  useEffect(() => {
    const element = track.current;
    if (!element || supportsScrollTimeline() || prefersReducedMotion()) return;
    element.setAttribute('data-scrub', '');
    let last = 0;
    const update = () => {
      const now = performance.now();
      if (now - last < 16) return;
      last = now;
      const box = element.getBoundingClientRect();
      const range = box.height - window.innerHeight;
      const progress = range > 0 ? Math.min(1, Math.max(0, -box.top / range)) : 1;
      element.style.setProperty('--p', progress.toFixed(4));
    };
    update();
    window.addEventListener('scroll', update, { passive: true });
    window.addEventListener('resize', update);
    return () => {
      window.removeEventListener('scroll', update);
      window.removeEventListener('resize', update);
    };
  }, [track]);
}

/**
 * One bill → four shares → all settled. A pinned, scroll-driven sequence:
 * the receipt tears into four strips, the exact shares appear under them
 * and a "Settled" stamp thumps onto each. The visual is decorative; the
 * three steps and every figure are also given as text.
 */
export function BillSplit() {
  const t = useT();
  const track = useRef<HTMLElement>(null);
  useScrollScrub(track);
  return (
    <section ref={track} id="split" aria-labelledby="split-title" className="ld-split">
      <div className="ld-split-stage">
        <div className="ld-wrap">
          <h2 id="split-title" className="sr-only">
            {t('landing.split.title')}
          </h2>

          <div className="ld-split-heads" aria-hidden="true">
            {(['one', 'four', 'settled'] as const).map((step) => (
              <div key={step} className={cx('ld-split-head', `ld-split-head--${step}`)}>
                <p className="ld-display ld-split-h">
                  <span className="ld-split-h-in">{t(`landing.split.${step}`)}</span>
                </p>
                <p className="ld-lede ld-split-sub">{t(`landing.split.${step}Sub`)}</p>
              </div>
            ))}
          </div>

          <div className="ld-split-visual" aria-hidden="true">
            <p className="ld-scribble ld-split-note">{t('landing.split.note')}</p>
            <div className="ld-strips">
              {bill.shares.map((share, index) => (
                <div key={share.person} className="ld-strip" style={vars({ '--i': index })}>
                  <div className="ld-strip-paper" style={{ clipPath: polygons[index] }}>
                    <Receipt />
                  </div>
                  <div className="ld-strip-tag ld-strip-tag--inline">
                    <span className="ld-chip ld-chip--neutral">
                      {t(`landing.fig.person.${share.person}`)}
                    </span>
                    <span className="ld-money ld-strip-share">{share.amount}</span>
                  </div>
                  <span className="ld-stamp ld-split-stamp">{t('landing.split.stamp')}</span>
                </div>
              ))}
            </div>
            <div className="ld-strip-tags">
              {bill.shares.map((share, index) => (
                <div
                  key={share.person}
                  className="ld-strip-tag ld-strip-tag--row"
                  style={vars({ '--i': index })}
                >
                  <span className="ld-chip ld-chip--neutral">
                    {t(`landing.fig.person.${share.person}`)}
                  </span>
                  <span className="ld-money ld-strip-share">{share.amount}</span>
                </div>
              ))}
            </div>
          </div>

          <ol className="ld-split-steps sr-only">
            <li>{t('landing.split.step1')}</li>
            <li>{t('landing.split.step2')}</li>
            <li>{t('landing.split.step3')}</li>
          </ol>
          <p className="ld-demo-caption ld-split-caption text-center">
            {t('landing.exampleLabel')}
          </p>
        </div>
      </div>
    </section>
  );
}
