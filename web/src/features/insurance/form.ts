/** Typed amounts go to the API as exact text (group separators removed). */
export function cleanDecimal(value: string): string {
  return value.trim().replace(/[,\s]/g, '');
}

/** Labels typed one per line (who is covered, nominees): blanks dropped. */
export function splitLabels(value: string): string[] {
  return value
    .split('\n')
    .map((line) => line.trim())
    .filter(Boolean);
}

/** Two label lists are the same (order kept). */
export function sameLabels(a: readonly string[], b: readonly string[]): boolean {
  return a.length === b.length && a.every((item, index) => item === b[index]);
}

/**
 * Montra keeps at most the last 4 letters or digits of a policy number: the
 * field never holds more (anything else typed is dropped), and the server
 * refuses a longer one anyway (masked_only).
 */
export function last4Input(value: string): string {
  return value.replace(/[^A-Za-z0-9]/g, '').slice(0, 4);
}
