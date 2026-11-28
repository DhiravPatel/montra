import type { Tone } from '@/shared/components/tones';
import type { AutomationRun } from './types';

/** The badge tone of a run (its undo, once one was asked for). */
export function runTone(run: AutomationRun): Tone {
  const status = run.undo_status === 'none' ? run.status : run.undo_status;
  switch (status) {
    case 'completed':
      return 'success';
    case 'failed':
      return 'danger';
    case 'cancelled':
      return 'warning';
    default:
      return 'info';
  }
}
