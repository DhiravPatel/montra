import { Icon, type IconName } from '@/shared/components/Icon';
import { TextLink } from '@/shared/components/TextLink';
import { paths } from '@/shared/config/paths';
import { useT } from '@/shared/i18n/I18nContext';
import type { MessageKey } from '@/shared/i18n/types';
import { cx } from '@/shared/utils/cx';
import { delay } from './motion';
import { SectionHeader } from './SectionHeader';
import { Stage } from './Stage';

interface Promise {
  icon: IconName;
  title: MessageKey;
  body: MessageKey;
  wide?: boolean;
}

const promises: readonly Promise[] = [
  { icon: 'key', title: 'landing.trust.noPasswords.title', body: 'landing.trust.noPasswords.body' },
  { icon: 'lock', title: 'landing.trust.ownerOnly.title', body: 'landing.trust.ownerOnly.body' },
  {
    icon: 'download',
    title: 'landing.trust.export.title',
    body: 'landing.trust.export.body',
    wide: true,
  },
  { icon: 'eye-off', title: 'landing.trust.noAds.title', body: 'landing.trust.noAds.body' },
  {
    icon: 'shield-check',
    title: 'landing.trust.twoStep.title',
    body: 'landing.trust.twoStep.body',
  },
  {
    icon: 'info',
    title: 'landing.trust.honest.title',
    body: 'landing.trust.honest.body',
    wide: true,
  },
];

/**
 * "Your data stays yours": your phone → Montra (encrypted) → you (export
 * or delete). The paths to banks, advertisers and data brokers are crossed
 * out. Drawn in SVG; decorative, described by the text next to it.
 */
function FlowDiagram() {
  const t = useT();
  return (
    <svg
      className="ld-flow"
      viewBox="0 0 520 300"
      aria-hidden="true"
      focusable="false"
      style={delay(0, 0, 300)}
    >
      {/* live path: phone → Montra → you */}
      <path className="ld-flow-line" d="M118 92 C 160 92, 170 92, 212 92" />
      <path className="ld-flow-line" d="M308 92 C 350 92, 360 92, 402 92" />

      {/* dead ends: Montra → banks / advertisers / data brokers */}
      <path className="ld-flow-dead" d="M260 132 C 260 170, 120 170, 92 206" />
      <path className="ld-flow-dead" d="M260 132 C 260 180, 260 190, 260 206" />
      <path className="ld-flow-dead" d="M260 132 C 260 170, 400 170, 428 206" />

      {/* nodes */}
      <g>
        <rect className="ld-flow-node" x="26" y="60" width="92" height="64" rx="16" />
        <g
          transform="translate(60 72)"
          fill="none"
          stroke="currentColor"
          strokeWidth="2"
          strokeLinecap="round"
          strokeLinejoin="round"
          style={{ color: 'var(--color-fg-muted)' }}
        >
          <rect x="4" y="0" width="16" height="26" rx="3" />
          <path d="M10 22h4" />
        </g>
        <text className="ld-flow-text" x="72" y="142" textAnchor="middle">
          {t('landing.trust.flow.phone')}
        </text>
      </g>

      <g>
        <rect
          className="ld-flow-node ld-flow-node--montra"
          x="212"
          y="52"
          width="96"
          height="80"
          rx="20"
        />
        <g className="ld-flow-lock" transform="translate(249 70)">
          <rect x="0" y="9" width="22" height="16" rx="3" />
          <path d="M4 9V6a7 7 0 0 1 14 0v3" />
        </g>
        <text className="ld-flow-text" x="260" y="120" textAnchor="middle">
          {t('landing.trust.flow.montra')}
        </text>
        <text className="ld-flow-text ld-flow-text--muted" x="260" y="150" textAnchor="middle">
          {t('landing.trust.flow.encrypted')}
        </text>
      </g>

      <g>
        <rect className="ld-flow-node" x="402" y="60" width="92" height="64" rx="16" />
        <g
          transform="translate(434 78)"
          fill="none"
          stroke="currentColor"
          strokeWidth="2"
          strokeLinecap="round"
          strokeLinejoin="round"
          style={{ color: 'var(--color-fg-muted)' }}
        >
          <circle cx="14" cy="8" r="6" />
          <path d="M2 30c0-7 5-12 12-12s12 5 12 12" />
        </g>
        <text className="ld-flow-text" x="448" y="142" textAnchor="middle">
          {t('landing.trust.flow.you')}
        </text>
        <text className="ld-flow-text ld-flow-text--muted" x="448" y="158" textAnchor="middle">
          {t('landing.trust.flow.export')}
        </text>
      </g>

      {/* crossed-out destinations */}
      {[
        { x: 92, key: 'landing.trust.flow.banks' as const, d: 0 },
        { x: 260, key: 'landing.trust.flow.ads' as const, d: 1 },
        { x: 428, key: 'landing.trust.flow.brokers' as const, d: 2 },
      ].map((dead) => (
        <g key={dead.key}>
          <rect
            className="ld-flow-node"
            x={dead.x - 46}
            y="206"
            width="92"
            height="44"
            rx="12"
            opacity="0.7"
          />
          <text className="ld-flow-text ld-flow-text--muted" x={dead.x} y="233" textAnchor="middle">
            {t(dead.key)}
          </text>
          <g className="ld-flow-x" style={delay(dead.d, 180)}>
            <path d={`M${String(dead.x - 12)} 266 l24 24`} />
            <path d={`M${String(dead.x + 12)} 266 l-24 24`} />
          </g>
        </g>
      ))}
    </svg>
  );
}

function PromiseTile({ icon, title, body, wide = false }: Promise, index: number) {
  const t = useT();
  return (
    <li
      key={title}
      className={cx('ld-tile ld-promise ld-a-tile', wide && 'ld-bento-wide')}
      style={delay(index, 90, 250)}
    >
      <span className="ld-promise-icon ld-draw" style={delay(index, 90, 250)}>
        <Icon name={icon} />
      </span>
      <h3 className="text-base font-semibold text-fg">{t(title)}</h3>
      <p className="ld-body text-sm">{t(body)}</p>
    </li>
  );
}

/** Privacy and trust: a bento of six true promises around the data-flow diagram. */
export function Trust() {
  const t = useT();
  return (
    <Stage id="privacy" aria-labelledby="privacy-title" className="ld-section">
      <div className="ld-wrap">
        <SectionHeader
          titleId="privacy-title"
          eyebrow="landing.trust.eyebrow"
          title="landing.trust.title"
          body="landing.trust.body"
          align="center"
        />
        <ul className="ld-bento mt-12">
          <li className="ld-tile ld-tile--static ld-bento-hero ld-a-tile p-5 sm:p-6">
            <p className="text-base font-semibold text-fg">{t('landing.trust.flow.title')}</p>
            <p className="ld-body mt-1 text-sm">{t('landing.trust.flow.summary')}</p>
            <div className="mt-4">
              <FlowDiagram />
            </div>
          </li>
          {promises.map((promise, index) => PromiseTile(promise, index))}
        </ul>
        <p
          className="ld-r mt-8 flex flex-wrap justify-center gap-x-6 gap-y-2 text-sm"
          style={delay(0, 0, 600)}
        >
          <TextLink to={paths.privacy}>{t('landing.trust.privacyLink')}</TextLink>
          <TextLink to={paths.securityInfo}>{t('landing.trust.securityLink')}</TextLink>
        </p>
      </div>
    </Stage>
  );
}
