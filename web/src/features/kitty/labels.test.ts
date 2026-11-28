import { describe, expect, it } from 'vitest';
import { createTranslator } from '@/shared/i18n/translate';
import { eventLabel } from './labels';

describe('kitty history labels', () => {
  it('names a holder replacement in English and Hindi', () => {
    const en = createTranslator('en', 'en-IN');
    const hi = createTranslator('hi', 'hi-IN');
    const names = { actor: 'Ravi Kumar', subject: 'Deleted member' };
    expect(en(eventLabel('holder_replacement_requested'), names)).toBe(
      'Ravi Kumar asked Deleted member to take over from the holder who deleted their account',
    );
    expect(en(eventLabel('holder_replaced'), names)).toBe(
      'Ravi Kumar took over the kitty from Deleted member',
    );
    expect(hi(eventLabel('holder_replaced'), names)).toBe(
      'Ravi Kumar ने Deleted member से किटी संभाली',
    );
    expect(eventLabel('holder_replaced')).not.toBe(eventLabel('something_new'));
  });

  it('names a treat withdrawn because the holder deleted their account, and period events', () => {
    const en = createTranslator('en', 'en-IN');
    const hi = createTranslator('hi', 'hi-IN');
    expect(en(eventLabel('treat_cancelled'), {})).toBe(
      'The treat was withdrawn because the holder deleted their account',
    );
    expect(hi(eventLabel('treat_cancelled'), {})).toBe(
      'रखने वाले के खाता हटाने से ट्रीट वापस ली गई',
    );
    expect(en(eventLabel('carried_in'), {})).toBe('Leftover carried in');
    expect(en(eventLabel('period_started'), {})).toBe('A new month started');
  });
});
