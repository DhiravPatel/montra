import type { Message } from '../../types';

/** English `cashCounter` messages: the shared notes-and-coins counter (source of truth for their keys). */
const messages = {
  'cashCounter.total': 'Total counted',
  'cashCounter.empty': 'No denominations yet. Add the notes and coins you hold.',
  'cashCounter.note': 'Note',
  'cashCounter.coin': 'Coin',
  'cashCounter.noteName': '{value} note',
  'cashCounter.coinName': '{value} coin',
  'cashCounter.less': 'One fewer {name}',
  'cashCounter.more': 'One more {name}',
  'cashCounter.quantity': 'How many {name}s',
  'cashCounter.subtotal': 'Subtotal',
  'cashCounter.addKind': 'Note or coin',
  'cashCounter.addValue': 'Add a denomination',
  'cashCounter.add': 'Add',
  'cashCounter.added': 'Denomination added.',
  'cashCounter.addInvalid': 'Enter the value printed on the note or coin.',
  'cashCounter.addDuplicate': 'This denomination is already on the counter.',
} as const satisfies Record<string, Message>;

export default messages;
