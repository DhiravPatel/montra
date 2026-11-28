/**
 * A short vibration on devices that support it (Android browsers); does
 * nothing elsewhere (desktop, iOS Safari) or when the browser refuses.
 */
export function haptic(pattern: number | number[]): void {
  if (typeof navigator === 'undefined' || !('vibrate' in navigator)) return;
  try {
    navigator.vibrate(pattern);
  } catch {
    // Vibration is a courtesy; never fail an action because of it.
  }
}
