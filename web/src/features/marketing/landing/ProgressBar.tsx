import { useEffect, useRef } from 'react';
import { prefersReducedMotion, supportsScrollTimeline } from './motion';

/**
 * A thin reading-progress line along the top. Driven by a CSS scroll
 * timeline where the browser supports it; otherwise (and under reduced
 * motion, where it simply tracks position without easing) a scroll
 * listener sets `--read`. Decorative: the scrollbar is the real control.
 */
export function ProgressBar() {
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const element = ref.current;
    if (!element) return;
    if (supportsScrollTimeline() && !prefersReducedMotion()) {
      element.setAttribute('data-timeline', 'css');
      return;
    }
    let frame = 0;
    const update = () => {
      frame = 0;
      const root = document.documentElement;
      const max = root.scrollHeight - root.clientHeight;
      const read = max > 0 ? Math.min(1, Math.max(0, root.scrollTop / max)) : 0;
      element.style.setProperty('--read', read.toFixed(4));
    };
    const onScroll = () => {
      if (frame === 0) frame = window.requestAnimationFrame(update);
    };
    update();
    window.addEventListener('scroll', onScroll, { passive: true });
    window.addEventListener('resize', onScroll);
    return () => {
      window.removeEventListener('scroll', onScroll);
      window.removeEventListener('resize', onScroll);
      if (frame !== 0) window.cancelAnimationFrame(frame);
    };
  }, []);
  return <div ref={ref} className="ld-progress" aria-hidden="true" />;
}
