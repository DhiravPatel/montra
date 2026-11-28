import { useEffect, useRef, useState } from 'react';
import { useAuth } from '@/shared/auth/AuthContext';
import { ButtonLink } from '@/shared/components/Button';
import { Icon } from '@/shared/components/Icon';
import { defaultSignedInPath, paths } from '@/shared/config/paths';
import { useT } from '@/shared/i18n/I18nContext';
import { cx } from '@/shared/utils/cx';
import { dinnerSplit, foodBudget, monthTotal } from './figures';
import { Meter } from './Meter';
import { delay, prefersReducedMotion, useMagnetic, usePointerParallax, vars } from './motion';
import { Odometer } from './Odometer';
import { PhoneFrame } from './PhoneFrame';
import type { ScreenId } from './screens';
import { Stage } from './Stage';
import { Words } from './Words';

/** Primary and secondary calls to action; signed-in visitors go to their account. */
export function Ctas({ center = false }: { center?: boolean }) {
  const t = useT();
  const { status } = useAuth();
  const magnet = useRef<HTMLSpanElement>(null);
  useMagnetic(magnet);
  return (
    <div className={cx('flex flex-wrap gap-3', center && 'justify-center')}>
      <span ref={magnet} className="ld-magnet">
        {status === 'authenticated' ? (
          <ButtonLink to={defaultSignedInPath} className="ld-press">
            {t('nav.goToAccount')}
            <Icon name="arrow-right" className="size-4" />
          </ButtonLink>
        ) : (
          <ButtonLink to={paths.signUp} className="ld-press">
            {t('landing.hero.cta.primary')}
            <Icon name="arrow-right" className="size-4" />
          </ButtonLink>
        )}
      </span>
      {status === 'authenticated' ? null : (
        <ButtonLink to={paths.signIn} variant="secondary" className="ld-press">
          {t('landing.hero.cta.secondary')}
        </ButtonLink>
      )}
    </div>
  );
}

/** The screens the hero phone cycles through, every few seconds. */
const cycle: readonly ScreenId[] = ['home', 'budget', 'group', 'insightDetail'];
const CYCLE_MS = 4000;

/**
 * Advances through the screens on a timer, except under reduced motion,
 * while paused, or while the tab is hidden. Returns the active index.
 */
function useScreenCycle(paused: boolean): number {
  const [index, setIndex] = useState(0);
  useEffect(() => {
    if (paused || prefersReducedMotion()) return;
    const tick = () => {
      if (document.visibilityState === 'hidden') return;
      setIndex((value) => (value + 1) % cycle.length);
    };
    const timer = window.setInterval(tick, CYCLE_MS);
    return () => {
      window.clearInterval(timer);
    };
  }, [paused]);
  return index;
}

function BudgetCard() {
  const t = useT();
  return (
    <div className="ld-card ld-card--deep p-4">
      <div className="flex flex-wrap items-center justify-between gap-x-2 gap-y-1">
        <p className="text-sm font-semibold text-fg">{t('landing.hero.budget.title')}</p>
        <span className="ld-chip ld-chip--success ld-a-pop" style={delay(0, 0, 1900)}>
          <Icon name="check" className="size-3" />
          {t('landing.hero.budget.pace')}
        </span>
      </div>
      <Meter
        percentBp={foodBudget.percentBp}
        markerBp={foodBudget.expectedBp}
        className="mt-3"
        style={delay(0, 0, 1300)}
      />
      <p className="ld-money mt-2 text-xs text-fg-muted">
        {t('landing.hero.budget.of', { spent: foodBudget.spent, limit: foodBudget.limit })}
      </p>
    </div>
  );
}

function SplitCard() {
  const t = useT();
  return (
    <div className="ld-card ld-card--deep p-4">
      <p className="text-sm font-semibold text-fg">{t('landing.hero.split.title')}</p>
      <p className="ld-money mt-0.5 text-lg font-bold text-fg">{dinnerSplit.total}</p>
      <ul className="mt-2">
        {dinnerSplit.shares.map((share, index) => (
          <li
            key={share.person}
            className="ld-a-left flex items-center gap-2 border-b border-line py-1.5 text-xs last:border-b-0"
            style={delay(index, 140, 1100)}
          >
            <span className="min-w-0 flex-1 truncate text-fg">
              {t(`landing.fig.person.${share.person}`)}
            </span>
            <span className="ld-money text-fg">{share.amount}</span>
            {share.payer ? (
              <span className="text-[0.6875rem] font-semibold text-fg-muted">
                {t('landing.hero.split.paid')}
              </span>
            ) : (
              <span
                className="ld-a-pop inline-flex size-4 items-center justify-center rounded-full bg-success-soft text-success"
                style={delay(index, 650, 1800)}
              >
                <Icon name="check" className="size-3" />
              </span>
            )}
          </li>
        ))}
      </ul>
    </div>
  );
}

function MonthCard() {
  const t = useT();
  return (
    <div className="ld-card ld-card--deep p-4">
      <p className="text-xs font-semibold uppercase tracking-wide text-fg-muted">
        {t('landing.hero.month.total')}
      </p>
      <p className="ld-money mt-1 text-2xl font-bold text-fg" style={delay(0, 0, 1500)}>
        <Odometer value={monthTotal.amount} />
      </p>
      <p className="mt-1 text-xs text-fg-muted">{t('landing.hero.month.title')}</p>
    </div>
  );
}

/**
 * The hero vignette. The whole composition is decorative (aria-hidden) and
 * described in one sentence of text; the visible pause control for the
 * cycling screens sits outside it.
 */
function HeroVignette() {
  const t = useT();
  const [paused, setPaused] = useState(false);
  const [held, setHeld] = useState(false);
  const index = useScreenCycle(paused || held);
  const active = cycle[index] ?? 'home';
  return (
    <div className="ld-vignette">
      <div className="ld-ambience" aria-hidden="true">
        <div className="ld-parallax" style={vars({ '--p': 36 })}>
          <div className="ld-hero-bg-grid ld-layer" style={vars({ '--z': 4 })} />
        </div>
        <div className="ld-hero-bg-glow ld-layer" style={vars({ '--z': -16 })} />
        <div className="ld-orbit ld-a-fade" style={delay(0, 0, 900)} />
        <div className="ld-orbit ld-orbit--2 ld-a-fade" style={delay(0, 0, 1200)} />
      </div>

      <div
        aria-hidden="true"
        onPointerEnter={() => {
          setHeld(true);
        }}
        onPointerLeave={() => {
          setHeld(false);
        }}
      >
        <div className="ld-device-wrap ld-a-device" style={delay(0, 0, 200)}>
          <div className="ld-device-float">
            <div className="ld-layer" style={vars({ '--z': 5 })}>
              <div className="ld-phone-tilt">
                <PhoneFrame screens={cycle} active={active} eager />
              </div>
            </div>
          </div>
          <div className="ld-floor" />
          <div className="ld-reflect" />

          <div className="ld-sat ld-sat--budget ld-a-pop" style={delay(0, 0, 1000)}>
            <div className="ld-parallax" style={vars({ '--p': 14 })}>
              <div className="ld-layer" style={vars({ '--z': 18, '--s': 1 })}>
                <BudgetCard />
              </div>
            </div>
          </div>
          <div className="ld-sat ld-sat--split ld-a-pop" style={delay(0, 0, 1200)}>
            <div className="ld-parallax" style={vars({ '--p': -10 })}>
              <div className="ld-layer" style={vars({ '--z': -8, '--s': 0.94 })}>
                <SplitCard />
              </div>
            </div>
          </div>
          <div className="ld-sat ld-sat--month ld-a-pop" style={delay(0, 0, 1400)}>
            <div className="ld-parallax" style={vars({ '--p': 22 })}>
              <div className="ld-layer" style={vars({ '--z': 26, '--s': 1.04 })}>
                <MonthCard />
              </div>
            </div>
          </div>
        </div>
      </div>

      <div className="ld-cycle-nav">
        <button
          type="button"
          className="ld-cycle-btn"
          aria-label={paused ? t('landing.hero.cycle.play') : t('landing.hero.cycle.pause')}
          onFocus={() => {
            setHeld(true);
          }}
          onBlur={() => {
            setHeld(false);
          }}
          onClick={() => {
            setPaused((value) => !value);
          }}
        >
          <Icon name={paused ? 'play' : 'pause'} className="size-3.5" />
        </button>
      </div>

      <p className="sr-only">
        {t('landing.hero.cycle.summary')} {t('landing.hero.summary')}
      </p>
    </div>
  );
}

export function Hero() {
  const t = useT();
  const stage = useRef<HTMLElement>(null);
  usePointerParallax(stage, 6);
  return (
    <Stage ref={stage} className="ld-hero" aria-labelledby="hero-title">
      <div className="ld-wrap ld-hero-grid">
        <div>
          <p className="ld-eyebrow ld-r">{t('landing.hero.eyebrow')}</p>
          <h1
            id="hero-title"
            tabIndex={-1}
            data-page-heading=""
            className="ld-display mt-5 outline-none"
          >
            <span style={delay(1, 110)}>
              <Words text={t('landing.hero.line1')} />
            </span>
            <span style={delay(2, 110)}>
              <Words text={t('landing.hero.line2')} from={2} />
            </span>
            <span className="ld-display-accent" style={delay(3, 110)}>
              <Words text={t('landing.hero.line3')} from={4} />
            </span>
          </h1>
          <p className="ld-lede ld-r mt-6 max-w-xl" style={delay(4, 110)}>
            {t('landing.hero.lede')}
          </p>
          <div className="ld-r mt-8" style={delay(5, 110)}>
            <Ctas />
          </div>
          <p className="ld-r mt-4 text-sm text-fg-muted" style={delay(6, 110)}>
            {t('landing.hero.note')}
          </p>
        </div>
        <div>
          <HeroVignette />
          <p className="ld-demo-caption text-center">{t('landing.screens.heroCaption')}</p>
        </div>
      </div>
    </Stage>
  );
}
