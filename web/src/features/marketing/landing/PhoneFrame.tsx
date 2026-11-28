import type { CSSProperties } from 'react';
import { useI18n } from '@/shared/i18n/I18nContext';
import { cx } from '@/shared/utils/cx';
import { vars } from './motion';
import { SCREEN_HEIGHT, SCREEN_WIDTH, type ScreenId, screenAlt, screenSrc } from './screens';
import { useResolvedTheme } from './useResolvedTheme';

interface ScreenImageProps {
  screen: ScreenId;
  active?: boolean;
  /** The first screen on the page loads eagerly; everything else lazily. */
  eager?: boolean;
}

/** One app screenshot, theme- and language-aware, sized to avoid layout shift. */
export function ScreenImage({ screen, active = true, eager = false }: ScreenImageProps) {
  const { t, lang } = useI18n();
  const theme = useResolvedTheme();
  return (
    <img
      src={screenSrc(screen, theme, lang)}
      alt={t(screenAlt[screen])}
      width={SCREEN_WIDTH}
      height={SCREEN_HEIGHT}
      loading={eager ? 'eager' : 'lazy'}
      decoding="async"
      draggable={false}
      data-screen={screen}
      data-active={active ? '' : undefined}
      aria-hidden={active ? undefined : 'true'}
      className="ld-phone-img"
    />
  );
}

interface PhoneFrameProps {
  /** Screens stacked in the frame; `active` picks the visible one. */
  screens: readonly ScreenId[];
  active?: ScreenId;
  eager?: boolean;
  /** Outer width of the device (any CSS length); defaults to the context's --phone-w. */
  width?: string;
  className?: string;
  style?: CSSProperties;
}

/**
 * A premium phone drawn in CSS, close to a current flagship: a polished
 * silver rim with antenna lines, an action key and volume keys on the
 * left and the power key on the right, a dark inset bezel, a screen box
 * locked to the 390 x 870 screenshots (so nothing is distorted), a
 * centred punch-hole over the screenshot's own status bar, a glass glare
 * that follows the tilt and a depth layer so the rim reads from an angle.
 * The chrome is decorative; the visible screenshot is an informative
 * image with alt text.
 */
export function PhoneFrame({
  screens,
  active,
  eager = false,
  width,
  className,
  style,
}: PhoneFrameProps) {
  const current = active ?? screens[0];
  const sizing = width ? vars({ '--phone-w': width }) : undefined;
  return (
    <div className={cx('ld-phone', className)} style={{ ...sizing, ...style }}>
      <span className="ld-phone-key ld-phone-key--action" aria-hidden="true" />
      <span className="ld-phone-key ld-phone-key--vol1" aria-hidden="true" />
      <span className="ld-phone-key ld-phone-key--vol2" aria-hidden="true" />
      <span className="ld-phone-key ld-phone-key--power" aria-hidden="true" />
      <span className="ld-phone-antenna ld-phone-antenna--l1" aria-hidden="true" />
      <span className="ld-phone-antenna ld-phone-antenna--l2" aria-hidden="true" />
      <span className="ld-phone-antenna ld-phone-antenna--r1" aria-hidden="true" />
      <span className="ld-phone-antenna ld-phone-antenna--r2" aria-hidden="true" />
      <div className="ld-phone-bezel">
        <div className="ld-phone-screen">
          {screens.map((screen, index) => (
            <ScreenImage
              key={screen}
              screen={screen}
              active={screen === current}
              eager={eager && index === 0}
            />
          ))}
          <span className="ld-phone-glare" aria-hidden="true" />
          <span className="ld-phone-hole" aria-hidden="true" />
        </div>
      </div>
    </div>
  );
}
