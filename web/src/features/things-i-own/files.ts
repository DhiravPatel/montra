export const PACK_FILENAME = 'claim-pack.pdf';

/** Saves a file from a short-lived signed link (the link is used once and never kept). */
export function downloadFromLink(url: string, filename: string): void {
  const anchor = document.createElement('a');
  anchor.href = url;
  anchor.download = filename;
  anchor.rel = 'noopener';
  document.body.append(anchor);
  anchor.click();
  anchor.remove();
}

/** Whether this browser can hand a file to the device's share sheet. */
export function canShareFiles(): boolean {
  if (typeof navigator.share !== 'function' || typeof navigator.canShare !== 'function') {
    return false;
  }
  try {
    return navigator.canShare({
      files: [new File([], PACK_FILENAME, { type: 'application/pdf' })],
    });
  } catch {
    return false;
  }
}
