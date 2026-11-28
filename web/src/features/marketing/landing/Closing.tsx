import { TextLink } from '@/shared/components/TextLink';
import { paths } from '@/shared/config/paths';
import { useT } from '@/shared/i18n/I18nContext';
import { Ctas } from './Hero';
import { LanguageToggle } from './LandingNav';
import { delay } from './motion';
import { Stage } from './Stage';

/** The closing call to action and links to the public information pages. */
export function Closing() {
  const t = useT();
  return (
    <Stage aria-labelledby="closing-title" className="ld-section">
      <div className="ld-wrap">
        <div className="ld-closing ld-tile ld-tile--static ld-a-tile">
          <h2 id="closing-title" className="ld-h2 ld-r">
            {t('landing.closing.title')}
          </h2>
          <p className="ld-lede ld-r mx-auto mt-4 max-w-xl" style={delay(1)}>
            {t('landing.closing.body')}
          </p>
          <div className="ld-r mt-8" style={delay(2)}>
            <Ctas center />
          </div>
          <nav aria-label={t('landing.closing.links')} className="ld-r mt-10" style={delay(3)}>
            <ul className="flex flex-wrap items-center justify-center gap-x-6 gap-y-3 text-sm">
              <li>
                <TextLink to={paths.privacy}>{t('nav.privacy')}</TextLink>
              </li>
              <li>
                <TextLink to={paths.securityInfo}>{t('nav.securityInfo')}</TextLink>
              </li>
              <li>
                <TextLink to={paths.terms}>{t('nav.terms')}</TextLink>
              </li>
              <li>
                <TextLink to={paths.contact}>{t('landing.closing.contact')}</TextLink>
              </li>
              <li>
                <LanguageToggle />
              </li>
            </ul>
          </nav>
        </div>
      </div>
    </Stage>
  );
}
