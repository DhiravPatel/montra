import { useEffect } from 'react';
import { setAnalyticsOptIn } from '@/shared/analytics/instance';
import { usePreferences } from '@/shared/finance/reference';

/**
 * Follows the signed-in person's `analytics_opt_in` preference (the same
 * setting as the product_analytics consent). Rendered inside the signed-in
 * routes only, so signing out turns product analytics off.
 */
export function ProductAnalyticsOptIn() {
  const optedIn = usePreferences().data?.analytics_opt_in === true;
  useEffect(() => {
    setAnalyticsOptIn(optedIn);
  }, [optedIn]);
  useEffect(
    () => () => {
      setAnalyticsOptIn(false);
    },
    [],
  );
  return null;
}
