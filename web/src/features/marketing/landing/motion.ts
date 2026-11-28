import { type CSSProperties, type RefObject, useEffect, useState } from 'react';

/**
 * Inline custom properties the landing stylesheet reads. Every animation is
 * CSS; React only sets the delay (`--d`), a stagger index (`--i`), a fill
 * share (`--to`) or a track position (`--at`). Under reduced motion the
 * stylesheet ignores the delays and shows the end state.
 */
export function vars(values: Readonly<Record<string, string | number>>): CSSProperties {
  return values;
}

/** A stagger delay: `index` steps of `step` milliseconds after `base`. */
export function delay(index: number, step = 90, base = 0): CSSProperties {
  return vars({ '--d': `${String(base + index * step)}ms` });
}

/** Either reduced-motion switch: the OS setting or the account setting on <html>. */
export function prefersReducedMotion(): boolean {
  if (typeof window === 'undefined') return false;
  return (
    document.documentElement.getAttribute('data-motion') === 'reduce' ||
    window.matchMedia('(prefers-reduced-motion: reduce)').matches
  );
}

export function supportsScrollTimeline(): boolean {
  // jsdom defines neither CSS nor CSS.supports.
  return (
    typeof CSS !== 'undefined' &&
    typeof CSS.supports === 'function' &&
    CSS.supports('animation-timeline: scroll()')
  );
}

/** A fine pointer (mouse or trackpad), where hover and cursor-following make sense. */
function hasFinePointer(): boolean {
  return window.matchMedia('(pointer: fine)').matches;
}

/** Re-evaluates reduced motion when the OS setting flips while the page is open. */
export function useReducedMotion(): boolean {
  const [reduced, setReduced] = useState(prefersReducedMotion);
  useEffect(() => {
    const query = window.matchMedia('(prefers-reduced-motion: reduce)');
    const update = () => {
      setReduced(prefersReducedMotion());
    };
    query.addEventListener('change', update);
    return () => {
      query.removeEventListener('change', update);
    };
  }, []);
  return reduced;
}

/**
 * Pointer parallax: as the mouse moves over `ref`, sets `--mx`/`--my`
 * (-1..1) and `--rx`/`--ry` (degrees) on it, which the stylesheet turns
 * into per-layer translations and the phone's 3D tilt. Fine pointers only,
 * never under reduced motion, one write per frame.
 */
export function usePointerParallax(ref: RefObject<HTMLElement | null>, tilt = 8): void {
  useEffect(() => {
    const element = ref.current;
    if (!element || prefersReducedMotion() || !hasFinePointer()) return;
    let frame = 0;
    let x = 0;
    let y = 0;
    const apply = () => {
      frame = 0;
      element.style.setProperty('--mx', x.toFixed(3));
      element.style.setProperty('--my', y.toFixed(3));
      element.style.setProperty('--rx', `${(-y * tilt).toFixed(2)}deg`);
      element.style.setProperty('--ry', `${(x * tilt).toFixed(2)}deg`);
    };
    const onMove = (event: PointerEvent) => {
      const box = element.getBoundingClientRect();
      x = ((event.clientX - box.left) / box.width) * 2 - 1;
      y = ((event.clientY - box.top) / box.height) * 2 - 1;
      if (frame === 0) frame = window.requestAnimationFrame(apply);
    };
    const onLeave = () => {
      x = 0;
      y = 0;
      if (frame === 0) frame = window.requestAnimationFrame(apply);
    };
    element.addEventListener('pointermove', onMove);
    element.addEventListener('pointerleave', onLeave);
    return () => {
      element.removeEventListener('pointermove', onMove);
      element.removeEventListener('pointerleave', onLeave);
      if (frame !== 0) window.cancelAnimationFrame(frame);
    };
  }, [ref, tilt]);
}

/**
 * Magnetic hover: the element eases a few pixels toward the cursor while
 * it is over it (`--mx`/`--my` in px). Fine pointers only, not under
 * reduced motion.
 */
export function useMagnetic(ref: RefObject<HTMLElement | null>, strength = 0.22): void {
  useEffect(() => {
    const element = ref.current;
    if (!element || prefersReducedMotion() || !hasFinePointer()) return;
    let frame = 0;
    let dx = 0;
    let dy = 0;
    const apply = () => {
      frame = 0;
      element.style.setProperty('--mx', `${dx.toFixed(1)}px`);
      element.style.setProperty('--my', `${dy.toFixed(1)}px`);
    };
    const onMove = (event: PointerEvent) => {
      const box = element.getBoundingClientRect();
      dx = (event.clientX - (box.left + box.width / 2)) * strength;
      dy = (event.clientY - (box.top + box.height / 2)) * strength;
      if (frame === 0) frame = window.requestAnimationFrame(apply);
    };
    const onLeave = () => {
      dx = 0;
      dy = 0;
      if (frame === 0) frame = window.requestAnimationFrame(apply);
    };
    element.addEventListener('pointermove', onMove);
    element.addEventListener('pointerleave', onLeave);
    return () => {
      element.removeEventListener('pointermove', onMove);
      element.removeEventListener('pointerleave', onLeave);
      if (frame !== 0) window.cancelAnimationFrame(frame);
    };
  }, [ref, strength]);
}

/**
 * Which of the given section ids is nearest the middle of the viewport
 * (the active chapter for the pinned phone and the chapter nav). Without
 * IntersectionObserver the first id stays active.
 */
export function useActiveSection(ids: readonly string[], rootMargin = '-45% 0px -45% 0px') {
  const [active, setActive] = useState<string | null>(null);
  const key = ids.join('|');
  useEffect(() => {
    if (typeof IntersectionObserver === 'undefined') return;
    const elements = key
      .split('|')
      .map((id) => document.getElementById(id))
      .filter((element): element is HTMLElement => element !== null);
    const observer = new IntersectionObserver(
      (entries) => {
        for (const entry of entries) {
          if (entry.isIntersecting) setActive(entry.target.id);
        }
      },
      { rootMargin, threshold: 0 },
    );
    for (const element of elements) observer.observe(element);
    return () => {
      observer.disconnect();
    };
  }, [key, rootMargin]);
  return active;
}

/**
 * Cursor spotlight for `.ld-tile`: one delegated pointermove listener on
 * the landing root writes `--sx`/`--sy` on the hovered tile (no React
 * re-render). Fine pointers only; never under reduced motion.
 */
export function useSpotlight(ref: RefObject<HTMLElement | null>): void {
  useEffect(() => {
    const root = ref.current;
    if (!root || prefersReducedMotion() || !hasFinePointer()) return;
    let frame = 0;
    let tile: HTMLElement | null = null;
    let x = 0;
    let y = 0;
    const apply = () => {
      frame = 0;
      if (!tile) return;
      const box = tile.getBoundingClientRect();
      tile.style.setProperty('--sx', `${(x - box.left).toFixed(0)}px`);
      tile.style.setProperty('--sy', `${(y - box.top).toFixed(0)}px`);
    };
    const onMove = (event: PointerEvent) => {
      const target = event.target instanceof Element ? event.target.closest('.ld-tile') : null;
      tile = target instanceof HTMLElement ? target : null;
      x = event.clientX;
      y = event.clientY;
      if (tile && frame === 0) frame = window.requestAnimationFrame(apply);
    };
    root.addEventListener('pointermove', onMove, { passive: true });
    return () => {
      root.removeEventListener('pointermove', onMove);
      if (frame !== 0) window.cancelAnimationFrame(frame);
    };
  }, [ref]);
}
