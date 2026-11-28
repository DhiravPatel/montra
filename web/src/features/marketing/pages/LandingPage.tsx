import { useRef } from 'react';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useT } from '@/shared/i18n/I18nContext';
import { Chapters } from '../landing/Chapters';
import { Closing } from '../landing/Closing';
import { Faq } from '../landing/Faq';
import { Free } from '../landing/Free';
import { Hero } from '../landing/Hero';
import { LandingNav } from '../landing/LandingNav';
import { useSpotlight } from '../landing/motion';
import { ProgressBar } from '../landing/ProgressBar';
import { BillSplit } from '../landing/BillSplit';
import { Ticker } from '../landing/Ticker';
import { Trust } from '../landing/Trust';
import '../landing/landing.css';

/**
 * The public landing page: the hero (a real Home screen in a phone with
 * example cards around it), a ticker, eight feature chapters beside a
 * pinned phone, a pinned receipt-split sequence (one bill, four shares,
 * all settled), privacy as a bento, "free, actually free", a chat-style
 * FAQ and the closing call to action.
 *
 * Every figure is a labelled example (figures.ts); every claim describes
 * what exists today (e2e/public.spec.ts checks the honesty rules). Motion
 * is CSS-only and switches off under either reduced-motion setting.
 */
export function LandingPage() {
  const t = useT();
  useDocumentTitle(t('landing.documentTitle'));
  const root = useRef<HTMLDivElement>(null);
  useSpotlight(root);
  return (
    <div ref={root} className="ld">
      <ProgressBar />
      <LandingNav />
      <Hero />
      <Ticker />
      <Chapters />
      <BillSplit />
      <Trust />
      <Free />
      <Faq />
      <Closing />
    </div>
  );
}
