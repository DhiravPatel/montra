import { NavLink, Outlet, useMatches } from 'react-router';
import { MAIN_CONTENT_ID } from '@/shared/accessibility/SkipLink';
import { useAuth } from '@/shared/auth/AuthContext';
import { ButtonLink } from '@/shared/components/Button';
import { defaultSignedInPath, paths } from '@/shared/config/paths';
import { useT } from '@/shared/i18n/I18nContext';
import { Logo } from './Logo';
import { PreferencesMenu } from './PreferencesMenu';
import { SiteFooter } from './SiteFooter';

const navLinkClasses =
  'rounded-md px-1 py-2 text-sm font-medium text-fg-muted hover:text-fg aria-[current=page]:text-fg aria-[current=page]:underline aria-[current=page]:underline-offset-8';

/**
 * A route sets `handle: { ownChrome: true }` when the page draws its own
 * top bar (the landing page: logo and theme toggle, language toggle in its
 * footer band), so this layout renders no header there.
 */
function usePageOwnsChrome(): boolean {
  return useMatches().some(
    (match) =>
      typeof match.handle === 'object' &&
      match.handle !== null &&
      'ownChrome' in match.handle &&
      match.handle.ownChrome === true,
  );
}

/** Layout for public pages: landing, information pages and auth flows. */
export function PublicLayout() {
  const t = useT();
  const { status } = useAuth();
  const ownChrome = usePageOwnsChrome();
  return (
    <div className="flex min-h-dvh flex-col">
      {ownChrome ? null : (
        <header className="sticky top-0 z-30 border-b border-line bg-surface/85 backdrop-blur-md">
          <div className="mx-auto flex max-w-6xl items-center justify-between gap-3 px-4 py-2 sm:px-6">
            <Logo to={paths.landing} />
            <nav aria-label={t('nav.public')} className="hidden md:block">
              <ul className="flex items-center gap-6">
                <li>
                  <NavLink to={paths.privacy} className={navLinkClasses}>
                    {t('nav.privacy')}
                  </NavLink>
                </li>
                <li>
                  <NavLink to={paths.securityInfo} className={navLinkClasses}>
                    {t('nav.securityInfo')}
                  </NavLink>
                </li>
              </ul>
            </nav>
            <div className="flex items-center gap-1 sm:gap-2">
              <PreferencesMenu />
              {status === 'authenticated' ? (
                <ButtonLink to={defaultSignedInPath} size="sm">
                  {t('nav.goToAccount')}
                </ButtonLink>
              ) : (
                <>
                  <ButtonLink to={paths.signIn} variant="ghost" size="sm">
                    {t('nav.signIn')}
                  </ButtonLink>
                  {/* Hidden on small screens, where the page itself offers sign-up. */}
                  <span className="hidden sm:block">
                    <ButtonLink to={paths.signUp} size="sm">
                      {t('nav.signUp')}
                    </ButtonLink>
                  </span>
                </>
              )}
            </div>
          </div>
        </header>
      )}
      <main
        id={MAIN_CONTENT_ID}
        tabIndex={-1}
        className="flex flex-1 flex-col outline-none [&>*]:flex-1"
      >
        <Outlet />
      </main>
      <SiteFooter />
    </div>
  );
}
