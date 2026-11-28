import { cx } from '@/shared/utils/cx';
import { vars } from './motion';

const DIGITS = ['0', '1', '2', '3', '4', '5', '6', '7', '8', '9'];

interface OdometerProps {
  /** A preformatted amount such as "₹5,874.84" (a constant, never computed here). */
  value: string;
  className?: string;
}

/**
 * Shows a constant amount with rolling digits. Each digit is a column of
 * 0–9 translated to the right row; the roll is a transform animation that
 * the stage starts. Decorative: callers put the amount in readable text
 * (the parent is aria-hidden and the figure is also described in prose).
 */
export function Odometer({ value, className }: OdometerProps) {
  return (
    <span className={cx('ld-odo ld-a-odo', className)}>
      {Array.from(value).map((char, index) => {
        if (!/\d/.test(char)) {
          return (
            <span key={index} className="ld-odo-static">
              {char}
            </span>
          );
        }
        return (
          <span key={index} className="ld-odo-col" style={vars({ '--n': char, '--i': index })}>
            {DIGITS.map((digit) => (
              <span key={digit}>{digit}</span>
            ))}
          </span>
        );
      })}
    </span>
  );
}
