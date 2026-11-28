/** Typed amounts and decimals go to the API as exact text (group separators removed). */
export function cleanDecimal(value: string): string {
  return value.trim().replace(/[,\s]/g, '');
}

/** The person's calendar date in their time zone (YYYY-MM-DD). */
export function todayIn(timeZone: string): string {
  try {
    return new Intl.DateTimeFormat('en-CA', {
      timeZone,
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
    }).format(new Date());
  } catch {
    return new Date().toISOString().slice(0, 10);
  }
}
