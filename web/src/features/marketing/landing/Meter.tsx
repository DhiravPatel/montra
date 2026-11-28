import type { CSSProperties } from 'react';
import { cx } from '@/shared/utils/cx';
import { vars } from './motion';

interface MeterProps {
  /** Share in basis points (10000 = 100 %), a precomputed constant. */
  percentBp: number;
  /** A reference point on the track, in basis points (e.g. "today"). */
  markerBp?: number;
  tone?: 'accent' | 'warning';
  className?: string;
  style?: CSSProperties;
}

/**
 * Decorative meter whose fill scales in (transform only). Lives inside
 * aria-hidden vignettes; the figures it shows are also written in text.
 */
export function Meter({ percentBp, markerBp, tone = 'accent', className, style }: MeterProps) {
  return (
    <div className={cx('ld-meter', className)} style={style}>
      <div
        className={cx('ld-meter-fill ld-a-fill', tone === 'warning' && 'ld-meter-fill--warning')}
        style={vars({ '--to': (Math.min(percentBp, 10_000) / 10_000).toFixed(4) })}
      />
      {markerBp === undefined ? null : (
        <div className="ld-meter-mark" style={vars({ '--at': (markerBp / 100).toFixed(2) })} />
      )}
    </div>
  );
}
