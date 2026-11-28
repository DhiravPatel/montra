import { useEffect, useRef, useState } from 'react';
import { Icon } from '@/shared/components/Icon';
import { useT } from '@/shared/i18n/I18nContext';
import type { MessageKey } from '@/shared/i18n/types';
import { prefersReducedMotion } from './motion';

const items: readonly MessageKey[] = [
  'landing.ticker.1',
  'landing.ticker.2',
  'landing.ticker.3',
  'landing.ticker.4',
  'landing.ticker.5',
  'landing.ticker.6',
  'landing.ticker.7',
  'landing.ticker.8',
  'landing.ticker.9',
  'landing.ticker.10',
];

/**
 * Nudges the marquee's playback rate with the scroll velocity (up to 3x
 * while scrolling fast, easing back to 1x when it stops). Uses the running
 * CSS animation through the Web Animations API; nothing under reduced motion.
 */
function useScrollVelocity(track: React.RefObject<HTMLElement | null>) {
  useEffect(() => {
    const element = track.current;
    if (!element || prefersReducedMotion()) return;
    let lastY = window.scrollY;
    let lastT = performance.now();
    let settle = 0;
    const rate = (value: number) => {
      for (const animation of element.getAnimations()) {
        animation.updatePlaybackRate(value);
      }
    };
    const onScroll = () => {
      const now = performance.now();
      const velocity = Math.abs(window.scrollY - lastY) / Math.max(1, now - lastT);
      lastY = window.scrollY;
      lastT = now;
      rate(Math.min(3, 1 + velocity * 1.2));
      window.clearTimeout(settle);
      settle = window.setTimeout(() => {
        rate(1);
      }, 180);
    };
    window.addEventListener('scroll', onScroll, { passive: true });
    return () => {
      window.removeEventListener('scroll', onScroll);
      window.clearTimeout(settle);
    };
  }, [track]);
}

/**
 * A marquee of short truths about Montra. The moving strip is decorative
 * (the list is also given to assistive technology once, statically); it
 * pauses on hover, on focus and with the pause button, speeds up a little
 * with fast scrolling, and under reduced motion becomes a static wrapped list.
 */
export function Ticker() {
  const t = useT();
  const [paused, setPaused] = useState(false);
  const track = useRef<HTMLDivElement>(null);
  useScrollVelocity(track);
  return (
    <section
      aria-label={t('landing.ticker.label')}
      className="ld-ticker"
      data-paused={paused ? 'true' : undefined}
    >
      <ul className="sr-only">
        {items.map((key) => (
          <li key={key}>{t(key)}</li>
        ))}
      </ul>
      <div aria-hidden="true" className="overflow-hidden">
        <div ref={track} className="ld-ticker-track">
          {items.map((key) => (
            <span key={key} className="ld-ticker-item">
              {t(key)}
            </span>
          ))}
          {items.map((key) => (
            <span key={`${key}-copy`} className="ld-ticker-item ld-ticker-copy">
              {t(key)}
            </span>
          ))}
        </div>
      </div>
      <div className="ld-ticker-fade" aria-hidden="true" />
      <div className="ld-ticker-fade ld-ticker-fade--end" aria-hidden="true" />
      <button
        type="button"
        className="ld-ticker-btn"
        aria-label={paused ? t('landing.ticker.play') : t('landing.ticker.pause')}
        onClick={() => {
          setPaused((value) => !value);
        }}
      >
        <Icon name={paused ? 'play' : 'pause'} className="size-4" />
      </button>
    </section>
  );
}
