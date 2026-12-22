import { useId } from 'react';
import { NavLink, Outlet, matchPath, useLocation, useMatches } from 'react-router';
import { MAIN_CONTENT_ID } from '@/shared/accessibility/SkipLink';
import { ReauthProvider } from '@/shared/auth/reauth/ReauthProvider';
import { Icon } from '@/shared/components/Icon';
import { Menu, MenuContent, MenuItem, MenuTrigger } from '@/shared/components/Menu';
import { paths } from '@/shared/config/paths';
import { useT } from '@/shared/i18n/I18nContext';
import { cx } from '@/shared/utils/cx';
import { Logo } from './Logo';
import { type NavSection, mobileMoreItemsFor, mobileTabs, navigationFor } from './navigation';
import { NotificationBell } from '@/features/notifications/components/NotificationBell';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { HeaderSearch } from '@/features/search/components/HeaderSearch';
import { HideAmountsButton } from '@/shared/privacy/HideAmountsButton';
import { PreferencesMenu } from './PreferencesMenu';
import { UserMenu } from './UserMenu';

// The current page: a raised pill, bold text, an accent icon and a bar at the
// start edge (shape and weight, not color alone).
const sidebarLink =
  'group relative flex min-h-11 items-center gap-3 rounded-md px-3 text-sm font-medium text-fg-muted ' +
  'transition-colors motion-reduce:transition-none hover:bg-surface-muted hover:text-fg ' +
  'before:absolute before:inset-y-3 before:start-0 before:w-1 before:rounded-full before:bg-transparent ' +
  'aria-[current=page]:bg-surface aria-[current=page]:font-bold aria-[current=page]:text-fg ' +
  'aria-[current=page]:shadow-card aria-[current=page]:before:bg-accent ' +
  '[&>svg]:shrink-0 aria-[current=page]:[&>svg]:text-accent';

// Labels never wrap mid-word; with large text the bar scrolls sideways
// inside itself instead of pushing the page wider.
const bottomLink =
  'group flex min-h-16 flex-1 flex-col items-center justify-center gap-1 px-2 pt-1.5 pb-1 text-xs font-medium whitespace-nowrap ' +
  'text-fg-muted aria-[current=page]:font-bold aria-[current=page]:text-fg';

// The icon sits in a pill that fills (and gains an outline, which survives
// forced-colors mode) on the current tab.
const bottomIcon =
  'flex h-8 w-14 items-center justify-center rounded-full border-2 border-transparent ' +
  'transition-colors motion-reduce:transition-none ' +
  'group-aria-[current=page]:border-accent group-aria-[current=page]:bg-accent-soft group-aria-[current=page]:text-accent';
const bottomIconCurrent = 'border-accent bg-accent-soft text-accent';

function SidebarSection({ section }: { section: NavSection }) {
  const t = useT();
  const headingId = useId();
  return (
    <div className="space-y-1">
      <p
        id={headingId}
        className="px-3 pt-4 pb-1.5 text-[0.6875rem] font-bold tracking-[0.08em] text-fg-muted uppercase"
      >
        {t(section.labelKey)}
      </p>
      <ul aria-labelledby={headingId} className="space-y-0.5">
        {section.items.map((item) => (
          <li key={item.id}>
            <NavLink to={item.to} className={sidebarLink}>
              <Icon name={item.icon} />
              {t(item.labelKey)}
            </NavLink>
          </li>
        ))}
      </ul>
    </div>
  );
}

/** Small screens: the destinations that do not fit the bottom bar. */
function MoreMenu() {
  const mobileMoreItems = mobileMoreItemsFor(useCurrentUser().platform_role);
  const t = useT();
  const { pathname } = useLocation();
  const current = mobileMoreItems.some((item) =>
    matchPath({ path: item.to, end: false }, pathname),
  );
  return (
    <Menu>
      <MenuTrigger
        className={cx(bottomLink, 'w-full cursor-pointer', current && 'font-bold text-fg')}
      >
        <span className={cx(bottomIcon, current && bottomIconCurrent)}>
          <Icon name="more-horizontal" />
        </span>
        {t('nav.more')}
      </MenuTrigger>
      <MenuContent label={t('nav.moreMenu')}>
        {mobileMoreItems.map((item) => (
          <MenuItem key={item.id} asChild>
            <NavLink to={item.to} className="flex items-center gap-2">
              <Icon name={item.icon} className="size-4" />
              {t(item.labelKey)}
            </NavLink>
          </MenuItem>
        ))}
      </MenuContent>
    </Menu>
  );
}

/**
 * Signed-in layout: sidebar on desktop, top bar + bottom navigation on small
 * screens. The current page is marked with aria-current plus a bar and bold
 * text, not color alone.
 */
/** Routes set `handle: { wide: true }` for data-dense screens (dashboard, lists). */
function useWideLayout(): boolean {
  return useMatches().some(
    (match) =>
      typeof match.handle === 'object' &&
      match.handle !== null &&
      'wide' in match.handle &&
      match.handle.wide === true,
  );
}

export function AppShell() {
  const t = useT();
  const wide = useWideLayout();
  const sections = navigationFor(useCurrentUser().platform_role);
  return (
    <ReauthProvider>
      <div className="min-h-dvh md:flex">
        {/* 16rem doubles with the text size; capped at 40 % of the screen so a
            tablet at 200 % text still leaves the page room to reflow. */}
        <aside className="sticky top-0 hidden h-dvh w-66 max-w-[40vw] shrink-0 flex-col border-e border-line bg-canvas md:flex">
          <div className="flex flex-wrap items-center justify-between gap-2 px-5 pt-4 pb-3">
            <Logo to={paths.dashboard} />
            <div className="flex items-center gap-1">
              <HideAmountsButton />
              <NotificationBell />
            </div>
          </div>
          <div className="px-4 pb-2 empty:hidden">
            <HeaderSearch />
          </div>
          <nav aria-label={t('nav.main')} className="flex-1 space-y-1 overflow-y-auto px-4 pb-4">
            {sections.map((section) => (
              <SidebarSection key={section.id} section={section} />
            ))}
          </nav>
          <div className="flex items-center gap-1 border-t border-line px-4 py-3">
            <div className="min-w-0 flex-1">
              <UserMenu />
            </div>
            <PreferencesMenu />
          </div>
        </aside>

        <div className="flex min-w-0 flex-1 flex-col">
          <header
            data-shell="header"
            className="sticky top-0 z-30 flex flex-wrap items-center justify-between gap-x-2 border-b border-line bg-surface/85 px-3 py-1 backdrop-blur-md md:hidden"
          >
            <Logo to={paths.dashboard} />
            {/* Wraps onto a second line with large text (no sideways scrolling). */}
            <div className="ms-auto flex min-w-0 flex-wrap items-center justify-end gap-1">
              <HeaderSearch compact />
              <HideAmountsButton />
              <NotificationBell compact />
              <PreferencesMenu />
              <UserMenu compact />
            </div>
          </header>
          <main
            id={MAIN_CONTENT_ID}
            tabIndex={-1}
            className="flex-1 px-4 pt-6 pb-32 outline-none sm:px-6 md:pb-16 lg:px-10 lg:pt-10"
          >
            <div className={wide ? 'mx-auto max-w-6xl' : 'mx-auto max-w-4xl'}>
              <Outlet />
            </div>
          </main>
        </div>

        <nav
          aria-label={t('nav.main')}
          data-shell="tabbar"
          className="fixed inset-x-0 bottom-0 z-30 border-t border-line bg-surface/90 pb-[env(safe-area-inset-bottom)] backdrop-blur-md md:hidden"
        >
          <ul className="flex overflow-x-auto overscroll-x-contain">
            {mobileTabs.map((item) => (
              <li key={item.id} className="flex flex-1 shrink-0">
                <NavLink to={item.to} className={bottomLink}>
                  <span className={bottomIcon}>
                    <Icon name={item.icon} />
                  </span>
                  {t(item.labelKey)}
                </NavLink>
              </li>
            ))}
            <li className="flex flex-1 shrink-0">
              <MoreMenu />
            </li>
          </ul>
        </nav>
      </div>
    </ReauthProvider>
  );
}
