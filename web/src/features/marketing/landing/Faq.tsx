import { useEffect, useId, useState } from 'react';
import { Icon } from '@/shared/components/Icon';
import { useT } from '@/shared/i18n/I18nContext';
import type { MessageKey } from '@/shared/i18n/types';
import { cx } from '@/shared/utils/cx';
import { delay, prefersReducedMotion } from './motion';
import { SectionHeader } from './SectionHeader';
import { Stage } from './Stage';

const faqItems: readonly { q: MessageKey; a: MessageKey }[] = [
  { q: 'landing.faq.bank.q', a: 'landing.faq.bank.a' },
  { q: 'landing.faq.ai.q', a: 'landing.faq.ai.a' },
  { q: 'landing.faq.free.q', a: 'landing.faq.free.a' },
  { q: 'landing.faq.settle.q', a: 'landing.faq.settle.a' },
  { q: 'landing.faq.hindi.q', a: 'landing.faq.hindi.a' },
  { q: 'landing.faq.data.q', a: 'landing.faq.data.a' },
  { q: 'landing.faq.ads.q', a: 'landing.faq.ads.a' },
  { q: 'landing.faq.currency.q', a: 'landing.faq.currency.a' },
];

/** How long the "typing" dots show before an answer (0 under reduced motion). */
const TYPING_MS = 650;

/**
 * One question bubble (a button) and the answer bubble it reveals, after
 * a short "typing" moment like a chat. The answer is in the document the
 * whole time it is open (the dots are only visual), so nothing is delayed
 * for assistive technology beyond the visual pause.
 */
function FaqItem({ q, a, index }: { q: MessageKey; a: MessageKey; index: number }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const [typing, setTyping] = useState(false);
  const answerId = useId();

  useEffect(() => {
    if (!typing) return;
    const timer = window.setTimeout(() => {
      setTyping(false);
    }, TYPING_MS);
    return () => {
      window.clearTimeout(timer);
    };
  }, [typing]);

  const toggle = () => {
    const next = !open;
    setOpen(next);
    setTyping(next && !prefersReducedMotion());
  };

  return (
    <li className="ld-r" style={delay(index, 60)}>
      <div className="ld-bubble-row">
        <span className="ld-bubble-avatar" aria-hidden="true">
          {t('landing.faq.you').charAt(0)}
        </span>
        <button
          type="button"
          className="ld-bubble-q ld-tile"
          aria-expanded={open}
          aria-controls={answerId}
          onClick={toggle}
        >
          <span className="ld-bubble-who">{t('landing.faq.you')}</span>
          <span className="flex items-start justify-between gap-3">
            <span>{t(q)}</span>
            <Icon
              name="chevron-down"
              className={cx(
                'mt-1 size-4 shrink-0 text-fg-muted transition-transform motion-reduce:transition-none',
                open && 'rotate-180',
              )}
            />
          </span>
        </button>
      </div>
      <div id={answerId} hidden={!open} className="mt-3">
        <div className="ld-bubble-row ld-bubble-row--me">
          <span className="ld-bubble-avatar ld-bubble-avatar--montra" aria-hidden="true">
            M
          </span>
          {typing ? (
            <div className="ld-bubble-a" aria-hidden="true">
              <span className="ld-bubble-who">{t('landing.faq.montra')}</span>
              <span className="ld-typing">
                <span />
                <span />
                <span />
              </span>
            </div>
          ) : null}
          <div className={cx('ld-bubble-a', typing && 'sr-only')}>
            <span className="ld-bubble-who">{t('landing.faq.montra')}</span>
            {t(a)}
          </div>
        </div>
      </div>
    </li>
  );
}

/** Questions as chat bubbles; tap or press a question to reveal the answer. */
export function Faq() {
  const t = useT();
  return (
    <Stage id="faq" aria-labelledby="faq-title" className="ld-section">
      <div className="ld-wrap">
        <div className="mx-auto max-w-3xl">
          <SectionHeader
            titleId="faq-title"
            eyebrow="landing.faq.eyebrow"
            title="landing.faq.title"
          />
          <p className="ld-r mt-3 text-sm text-fg-muted" style={delay(2)}>
            {t('landing.faq.hint')}
          </p>
          <ul className="ld-faq-list mt-10">
            {faqItems.map((item, index) => (
              <FaqItem key={item.q} q={item.q} a={item.a} index={index} />
            ))}
          </ul>
        </div>
      </div>
    </Stage>
  );
}
