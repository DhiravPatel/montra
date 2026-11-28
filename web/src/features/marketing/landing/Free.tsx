import { useT } from '@/shared/i18n/I18nContext';
import type { MessageKey } from '@/shared/i18n/types';
import { delay } from './motion';
import { Stage } from './Stage';
import { Words } from './Words';

const none: readonly MessageKey[] = [
  'landing.free.none.plans',
  'landing.free.none.pro',
  'landing.free.none.paywall',
  'landing.free.none.upgrade',
  'landing.free.none.ads',
];

/** Free, actually free: one wide tile, the crossed-out list and one calm line. */
export function Free() {
  const t = useT();
  return (
    <Stage id="free" aria-labelledby="free-title" className="ld-section">
      <div className="ld-wrap">
        <div className="ld-tile ld-tile--static ld-free-tile ld-a-tile">
          <p className="ld-eyebrow ld-r">{t('landing.free.eyebrow')}</p>
          <ul className="ld-none-list mt-8 justify-center" aria-hidden="true">
            {none.map((key, index) => (
              <li
                key={key}
                className="ld-none ld-a-strike ld-a-flipin"
                style={delay(index, 180, 500)}
              >
                {t(key)}
              </li>
            ))}
          </ul>
          <p className="sr-only">{t('landing.free.summary')}</p>
          <h2 id="free-title" className="ld-h2 mx-auto mt-10 max-w-3xl" style={delay(0, 0, 1400)}>
            <Words text={t('landing.free.title')} />
          </h2>
          <p className="ld-lede ld-r mx-auto mt-5 max-w-2xl" style={delay(0, 0, 1700)}>
            {t('landing.free.body')}
          </p>
        </div>
      </div>
    </Stage>
  );
}
