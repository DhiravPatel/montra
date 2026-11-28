import { useId } from 'react';
import { Logo } from '@/shared/components/Logo';
import { paths } from '@/shared/config/paths';
import { useI18n } from '@/shared/i18n/I18nContext';
import { languageEndonyms, supportedLanguages } from '@/shared/i18n/languages';
import { useTheme } from '@/shared/theme/ThemeContext';
import { useResolvedTheme } from './useResolvedTheme';

/**
 * A visible English / हिन्दी toggle. It drives the same language mechanism
 * as the preferences menu in the header (saved per device), so the choice
 * carries into the rest of the app.
 */
export function LanguageToggle() {
  const { t, lang, setLanguage } = useI18n();
  return (
    <div role="group" aria-label={t('landing.language.label')} className="ld-lang">
      {supportedLanguages.map((code) => (
        <button
          key={code}
          type="button"
          lang={code}
          aria-pressed={lang === code}
          className="ld-lang-btn"
          onClick={() => {
            if (code !== lang) setLanguage(code);
          }}
        >
          {languageEndonyms[code]}
        </button>
      ))}
    </div>
  );
}

const RAYS = [0, 45, 90, 135, 180, 225, 270, 315];

/** A sun that morphs into a crescent: rays shrink away, a bite slides over the disc. */
function SunMoon() {
  const id = useId();
  return (
    <svg viewBox="0 0 24 24" className="ld-sm" aria-hidden="true" focusable="false">
      <g className="ld-sm-rays" stroke="currentColor" strokeWidth="2" strokeLinecap="round">
        {RAYS.map((angle) => (
          <line
            key={angle}
            x1="12"
            y1="2.5"
            x2="12"
            y2="5"
            transform={`rotate(${String(angle)} 12 12)`}
          />
        ))}
      </g>
      <mask id={id}>
        <rect width="24" height="24" fill="#fff" />
        <circle className="ld-sm-bite" cx="15.5" cy="8.5" r="5.2" fill="#000" />
      </mask>
      <circle
        className="ld-sm-core"
        cx="12"
        cy="12"
        r="5"
        fill="currentColor"
        mask={`url(#${id})`}
      />
    </svg>
  );
}

/**
 * A light/dark button on the same per-device preference as the header's
 * preferences menu (`montra.theme`, applied before first paint by
 * public/theme-init.js). With no choice made it follows the system
 * setting; pressing it picks the opposite of what is showing. Its name
 * says what it switches to and `aria-pressed` says whether dark is on.
 */
export function ThemeToggle() {
  const { t } = useI18n();
  const { setPreference } = useTheme();
  const dark = useResolvedTheme() === 'dark';
  return (
    <button
      type="button"
      className="ld-theme-btn"
      aria-pressed={dark}
      aria-label={dark ? t('landing.theme.toLight') : t('landing.theme.toDark')}
      data-theme-choice={dark ? 'dark' : 'light'}
      onClick={() => {
        setPreference(dark ? 'light' : 'dark');
      }}
    >
      <SunMoon />
    </button>
  );
}

/**
 * The landing page's only top bar: the logo (home) on the left and the
 * theme toggle on the right, sticky with a blur. The public header is not
 * rendered on this route (routes.tsx, `handle.ownChrome`); the language
 * toggle sits in the closing band.
 */
export function LandingNav() {
  return (
    <div className="ld-subnav">
      <div className="ld-wrap flex items-center justify-between gap-3 py-1.5">
        <Logo to={paths.landing} />
        <ThemeToggle />
      </div>
    </div>
  );
}
