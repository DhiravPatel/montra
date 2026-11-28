/**
 * Cash-flow Forecast query keys. They start with `finance`: the forecast
 * reads every account balance and every schedule, so any finance write
 * (a transaction, a bill paid, an account archived) refreshes it.
 */
export const forecastKeys = {
  all: ['finance', 'forecast'] as const,
  forecast: (horizon: number, includePending: boolean | null) =>
    ['finance', 'forecast', 'projection', horizon, includePending] as const,
  safeToSpend: () => ['finance', 'forecast', 'safe-to-spend'] as const,
  planned: (status: string) => ['finance', 'forecast', 'planned', status] as const,
  candidates: (id: string) => ['finance', 'forecast', 'candidates', id] as const,
  settings: () => ['finance', 'forecast', 'settings'] as const,
};
