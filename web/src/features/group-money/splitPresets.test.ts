import { describe, expect, it } from 'vitest';
import { applyPreset, isPresetMethod, presetMembers } from './splitPresets';

const rows = [
  { userId: 'me', included: true, value: '' },
  { userId: 'asha', included: true, value: '5' },
  { userId: 'ravi', included: true, value: '' },
];

describe('split presets', () => {
  it('applies the saved values and leaves everyone else out', () => {
    const preset = {
      members: [
        { user_id: 'me', display_name: 'You', value: '60', active: true },
        { user_id: 'ravi', display_name: 'Ravi', value: '40', active: true },
        { user_id: 'gone', display_name: 'Former', value: '10', active: false },
      ],
    };
    expect(applyPreset(preset, rows)).toEqual([
      { userId: 'me', included: true, value: '60' },
      { userId: 'asha', included: false, value: '' },
      { userId: 'ravi', included: true, value: '40' },
    ]);
  });

  it('saves only the people who are in the split with a value', () => {
    expect(
      presetMembers([
        { userId: 'me', included: true, value: ' 2 ' },
        { userId: 'asha', included: false, value: '3' },
        { userId: 'ravi', included: true, value: '' },
      ]),
    ).toEqual([{ user_id: 'me', value: '2' }]);
  });

  it('saves percentage and shares splits only', () => {
    expect(['equal', 'exact', 'percentage', 'shares', 'itemized'].filter(isPresetMethod)).toEqual([
      'percentage',
      'shares',
    ]);
  });
});
