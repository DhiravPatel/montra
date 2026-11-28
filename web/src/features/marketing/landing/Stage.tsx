import { type ComponentProps, type ElementType, type RefObject, useEffect, useRef } from 'react';
import { cx } from '@/shared/utils/cx';

type StageProps<T extends ElementType> = {
  as?: T;
  className?: string;
  ref?: RefObject<HTMLElement | null>;
} & Omit<ComponentProps<T>, 'as' | 'className' | 'ref'>;

/**
 * A region whose animations start when it scrolls into view. The hook sets
 * `data-inview` once (the stylesheet does the rest), so there is no React
 * re-render on scroll. Without IntersectionObserver the attribute is set
 * at once, and under reduced motion the stylesheet never hides anything
 * in the first place, so the content is always readable.
 */
export function Stage<T extends ElementType = 'section'>({
  as,
  className,
  ref: outerRef,
  ...rest
}: StageProps<T>) {
  const ref = useRef<HTMLElement>(null);
  const setRef = (node: HTMLElement | null) => {
    ref.current = node;
    if (outerRef) outerRef.current = node;
  };
  useEffect(() => {
    const element = ref.current;
    if (!element) return;
    if (typeof IntersectionObserver === 'undefined') {
      element.setAttribute('data-inview', '');
      return;
    }
    const observer = new IntersectionObserver(
      (entries) => {
        if (!entries.some((entry) => entry.isIntersecting)) return;
        element.setAttribute('data-inview', '');
        observer.disconnect();
      },
      { rootMargin: '0px 0px -12% 0px', threshold: 0 },
    );
    observer.observe(element);
    return () => {
      observer.disconnect();
    };
  }, []);
  const Component: ElementType = as ?? 'section';
  return <Component ref={setRef} className={cx('ld-stage', className)} {...rest} />;
}
