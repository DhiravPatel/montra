import { RouterProvider, createBrowserRouter } from 'react-router';
import { installAnalyticsFlush, reportScreen } from '@/shared/analytics/instance';
import { observeScreenViews } from '@/shared/analytics/routeTemplate';
import { AppErrorBoundary } from './error-boundaries/AppErrorBoundary';
import { AppProviders } from './providers/AppProviders';
import { createQueryClient } from './providers/queryClient';
import { routes } from './router/routes';

const queryClient = createQueryClient();
const router = createBrowserRouter(routes);
// Product analytics (PA-001): screen views by route template from the router
// definitions; sent only while the signed-in person has opted in.
observeScreenViews(router, reportScreen);
installAnalyticsFlush();

export function App() {
  return (
    <AppErrorBoundary>
      <AppProviders queryClient={queryClient}>
        <RouterProvider router={router} />
      </AppProviders>
    </AppErrorBoundary>
  );
}
