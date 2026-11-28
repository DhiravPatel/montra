import { isRouteTemplate } from './productAnalytics';

/** The part of a router match this module reads: the route definition's path. */
export interface RouteMatchLike {
  route: { path?: string | undefined; index?: boolean | undefined };
}

/**
 * The route template of the current location, built from the router
 * definitions of the matched routes (for example `/budgets/:budgetId`),
 * never from the URL. Null for the catch-all route and for templates the API
 * would refuse.
 */
export function routeTemplateFromMatches(matches: readonly RouteMatchLike[]): string | null {
  const segments: string[] = [];
  for (const { route } of matches) {
    const path = route.path;
    if (!path) continue; // layout and index routes add no segment
    if (path.includes('*')) return null;
    segments.push(...path.split('/').filter(Boolean));
  }
  const template = `/${segments.join('/')}`;
  return isRouteTemplate(template) ? template : null;
}

interface RouterLike {
  state: { matches: readonly RouteMatchLike[]; navigation: { state: string } };
  subscribe(listener: (state: RouterLike['state']) => void): () => void;
}

/**
 * Reports a screen view for every settled navigation of `router` (and the
 * first page). The analytics module drops it unless the person opted in.
 */
export function observeScreenViews(
  router: RouterLike,
  report: (template: string) => void,
): () => void {
  const emit = (state: RouterLike['state']) => {
    if (state.navigation.state !== 'idle') return;
    const template = routeTemplateFromMatches(state.matches);
    if (template) report(template);
  };
  emit(router.state);
  return router.subscribe(emit);
}
