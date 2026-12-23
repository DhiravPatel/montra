import type { ReactNode } from 'react';
import { Link } from 'react-router';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { Button } from '@/shared/components/Button';
import { Icon, type IconName } from '@/shared/components/Icon';
import { MoneyText } from '@/shared/components/MoneyText';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { TextLink } from '@/shared/components/TextLink';
import { VirtualList } from '@/shared/components/VirtualList';
import {
  accountPath,
  billPath,
  budgetPath,
  cardPath,
  claimPath,
  goalPath,
  groupPath,
  iouPath,
  loanPath,
  merchantPath,
  ownedItemPath,
  priceBookProductPath,
  paths,
  postPath,
  recurringPath,
  subscriptionPath,
  taxEntryPath,
  thinkTwiceItemPath,
  giftEventPath,
  giftFamilyPath,
  holdingPath,
  policyPath,
  renewalPath,
  transactionPath,
  withQuery,
} from '@/shared/config/paths';
import {
  accountTypeIcon,
  isAccountType,
  TRANSACTION_TYPES,
  transactionTypeLabel,
} from '@/shared/finance/labels';
import { transactionIcon } from '@/shared/finance/transactionDisplay';
import type { TransactionType } from '@/shared/finance/types';
import { formatDate, formatLocalDate, parseTimestamp } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { sectionHeadingId } from '../ids';
import {
  claimStatusLabel,
  hitKindLabel,
  iouStatusLabel,
  loanStateLabel,
  loanTypeLabel,
  ownedStatusLabel,
  scopeLabel,
  sectionIcon,
  taxCategoryLabel,
} from '../labels';
import { ALL_SECTIONS_LIMIT, ONE_SECTION_LIMIT, SEARCH_SECTIONS } from '../query';
import type {
  CardHit,
  ClaimHit,
  IOUHit,
  LoanHit,
  NamedHit,
  NamedSection,
  OwnedItemHit,
  TrackedProductHit,
  HoldingHit,
  DocumentHit,
  PolicyHit,
  PostHit,
  SearchResults,
  SearchScope,
  SearchSection,
  TransactionHit,
  UserHit,
  TaxEntryHit,
} from '../types';
import { holdingTypeLabel, statusLabel as holdingStatusLabel } from '@/features/investments/labels';
import { policyKindLabel, policyStatusLook } from '@/features/insurance/labels';
import { kindLabel as documentKindLabel } from '@/features/renewals/labels';
import { Highlight } from './Highlight';

const rowClasses = 'flex min-h-11 items-center gap-3 rounded-md px-2 py-2.5 hover:bg-surface-muted';

function isTransactionType(value: string): value is TransactionType {
  return (TRANSACTION_TYPES as readonly string[]).includes(value);
}

function RowIcon({ name }: { name: IconName }) {
  return (
    <span className="inline-flex size-10 shrink-0 items-center justify-center rounded-full bg-surface-muted text-fg-muted">
      <Icon name={name} className="size-4" />
    </span>
  );
}

function RowText({ title, details }: { title: ReactNode; details?: ReactNode }) {
  return (
    <span className="min-w-0 flex-1">
      <span className="block truncate font-semibold text-fg">{title}</span>
      {details ? <span className="block text-sm text-fg-muted">{details}</span> : null}
    </span>
  );
}

function TransactionRow({ hit, query }: { hit: TransactionHit; query: string }) {
  const { t, formatLocale } = useI18n();
  const type = isTransactionType(hit.type) ? hit.type : null;
  const typeLabel = type ? t(transactionTypeLabel[type]) : null;
  const title = hit.merchant || hit.description || typeLabel || t('search.tx.untitled');
  const details = [
    hit.merchant && hit.description ? hit.description : null,
    typeLabel,
    formatLocalDate(hit.local_date, formatLocale),
  ].filter(Boolean);
  return (
    <Link to={transactionPath(hit.id)} className={rowClasses}>
      <RowIcon name={type ? transactionIcon(type) : 'list'} />
      <RowText
        title={<Highlight text={title} query={query} />}
        details={
          <>
            {details.join(' · ')}
            {hit.shared ? (
              <span className="mt-1 block">
                <StatusBadge tone="info" icon="users">
                  {t('search.tx.shared')}
                </StatusBadge>
              </span>
            ) : null}
          </>
        }
      />
      <MoneyText money={hit.amount} className="shrink-0 font-semibold text-fg" />
    </Link>
  );
}

/**
 * Where a named hit opens (IDs only). Categories have no page of their
 * own, so a category opens the transactions recorded in it.
 */
const namedPath: Readonly<Record<NamedSection, (id: string) => string>> = {
  accounts: accountPath,
  merchants: merchantPath,
  categories: (id) => withQuery(paths.transactions, { category_id: id }),
  budgets: budgetPath,
  bills: billPath,
  subscriptions: subscriptionPath,
  recurring_rules: recurringPath,
  goals: goalPath,
  wishlist_items: thinkTwiceItemPath,
  gift_families: giftFamilyPath,
  gift_events: giftEventPath,
  groups: groupPath,
};

function NamedRow({
  hit,
  section,
  query,
}: {
  hit: NamedHit;
  section: NamedSection;
  query: string;
}) {
  const { t } = useI18n();
  const kind = hitKindLabel(section, hit.kind);
  const icon =
    section === 'accounts' && hit.kind && isAccountType(hit.kind)
      ? accountTypeIcon[hit.kind]
      : sectionIcon[section];
  return (
    <Link to={namedPath[section](hit.id)} className={rowClasses}>
      <RowIcon name={icon} />
      <RowText
        title={<Highlight text={hit.name} query={query} />}
        details={kind ? t(kind) : null}
      />
      <Icon name="chevron-right" className="text-fg-muted" />
    </Link>
  );
}

/** An IOU found by the other person's name; the API sends a code, never display text, for a deleted or hidden person. */
function IouRow({ hit, query }: { hit: IOUHit; query: string }) {
  const { t } = useI18n();
  const title =
    hit.party_kind === 'named' && hit.name ? (
      <Highlight text={hit.name} query={query} />
    ) : (
      t(hit.party_kind === 'deleted' ? 'search.iou.deleted' : 'search.iou.montraUser')
    );
  return (
    <Link to={iouPath(hit.id)} className={rowClasses}>
      <RowIcon name={sectionIcon.ious} />
      <RowText title={title} details={t(iouStatusLabel[hit.status])} />
      <Icon name="chevron-right" className="text-fg-muted" />
    </Link>
  );
}

/** A Things I Own item found by name, model or serial number (the serial is never shown here). */
function OwnedItemRow({ hit, query }: { hit: OwnedItemHit; query: string }) {
  const { t } = useI18n();
  const details = [hit.model, t(ownedStatusLabel[hit.status])].filter(Boolean).join(' · ');
  return (
    <Link to={ownedItemPath(hit.id)} className={rowClasses}>
      <RowIcon name={sectionIcon.owned_items} />
      <RowText title={<Highlight text={hit.name} query={query} />} details={details} />
      <Icon name="chevron-right" className="text-fg-muted" />
    </Link>
  );
}

/** A reimbursement claim found by title, payer or reference. */
function ClaimRow({ hit, query }: { hit: ClaimHit; query: string }) {
  const { t } = useI18n();
  const details = [hit.payer_name, t(claimStatusLabel[hit.status])].join(' · ');
  return (
    <Link to={claimPath(hit.id)} className={rowClasses}>
      <RowIcon name={sectionIcon.claims} />
      <RowText title={<Highlight text={hit.title} query={query} />} details={details} />
      <Icon name="chevron-right" className="text-fg-muted" />
    </Link>
  );
}

/** A loan found by its lender label (closed and archived ones included). */
function LoanRow({ hit, query }: { hit: LoanHit; query: string }) {
  const { t } = useI18n();
  const details = [t(loanTypeLabel[hit.loan_type]), t(loanStateLabel[hit.state])].join(' · ');
  return (
    <Link to={loanPath(hit.id)} className={rowClasses}>
      <RowIcon name={sectionIcon.loans} />
      <RowText title={<Highlight text={hit.lender_label} query={query} />} details={details} />
      <Icon name="chevron-right" className="text-fg-muted" />
    </Link>
  );
}

/** A Tax Saver entry found by its description (removed ones included), with its year and category. */
function TaxEntryRow({ hit, query }: { hit: TaxEntryHit; query: string }) {
  const { t } = useI18n();
  const fy = `${hit.start_year}-${String((hit.start_year + 1) % 100).padStart(2, '0')}`;
  const details = [
    t('search.kind.tax.fy', { fy }),
    t(taxCategoryLabel[hit.category]),
    hit.removed ? t('search.kind.tax.removed') : null,
  ]
    .filter(Boolean)
    .join(' · ');
  return (
    <Link to={taxEntryPath(hit.id)} className={rowClasses}>
      <RowIcon name={sectionIcon.tax_entries} />
      <RowText title={<Highlight text={hit.description} query={query} />} details={details} />
      <Icon name="chevron-right" className="text-fg-muted" />
    </Link>
  );
}

/** A managed credit card found by its name (archived ones included). */
function CardRow({ hit, query }: { hit: CardHit; query: string }) {
  const { t } = useI18n();
  const details = [
    hit.last4 ? t('search.kind.card.last4', { last4: hit.last4 }) : null,
    hit.archived ? t('search.kind.card.archived') : null,
  ]
    .filter(Boolean)
    .join(' · ');
  return (
    <Link to={cardPath(hit.id)} className={rowClasses}>
      <RowIcon name={sectionIcon.cards} />
      <RowText title={<Highlight text={hit.name} query={query} />} details={details} />
      <Icon name="chevron-right" className="text-fg-muted" />
    </Link>
  );
}

/** A My Price Book product found by name or group (archived ones included). */
function TrackedProductRow({ hit, query }: { hit: TrackedProductHit; query: string }) {
  const { t } = useI18n();
  const details = [hit.group, hit.archived ? t('search.kind.tracked.archived') : null]
    .filter(Boolean)
    .join(' · ');
  return (
    <Link to={priceBookProductPath(hit.id)} className={rowClasses}>
      <RowIcon name={sectionIcon.tracked_products} />
      <RowText title={<Highlight text={hit.name} query={query} />} details={details} />
      <Icon name="chevron-right" className="text-fg-muted" />
    </Link>
  );
}

/** An Insurance Tracker policy found by label or insurer label (ended ones included). */
function PolicyRow({ hit, query }: { hit: PolicyHit; query: string }) {
  const { t } = useI18n();
  const details = [
    t(policyKindLabel[hit.kind]),
    hit.insurer_label,
    hit.status === 'active' ? null : t(policyStatusLook[hit.status].label),
  ]
    .filter(Boolean)
    .join(' · ');
  return (
    <Link to={policyPath(hit.id)} className={rowClasses}>
      <RowIcon name={sectionIcon.policies} />
      <RowText title={<Highlight text={hit.label} query={query} />} details={details} />
      <Icon name="chevron-right" className="text-fg-muted" />
    </Link>
  );
}

/** A Renewals and Documents document found by label or holder (archived ones included). */
function DocumentRow({ hit, query }: { hit: DocumentHit; query: string }) {
  const { t, formatLocale } = useI18n();
  const details = [
    t(documentKindLabel[hit.kind]),
    hit.holder_label,
    t('search.documentExpires', { date: formatLocalDate(hit.expires_on, formatLocale) }),
    hit.archived ? t('search.kind.document.archived') : null,
  ]
    .filter(Boolean)
    .join(' · ');
  return (
    <Link to={renewalPath(hit.id)} className={rowClasses}>
      <RowIcon name={sectionIcon.documents} />
      <RowText title={<Highlight text={hit.label} query={query} />} details={details} />
      <Icon name="chevron-right" className="text-fg-muted" />
    </Link>
  );
}

/** An Investments holding found by label or institution (ended ones included). */
function HoldingRow({ hit, query }: { hit: HoldingHit; query: string }) {
  const { t } = useI18n();
  const details = [
    t(holdingTypeLabel[hit.holding_type]),
    hit.institution_label,
    hit.status === 'active' ? null : t(holdingStatusLabel[hit.status]),
  ]
    .filter(Boolean)
    .join(' · ');
  return (
    <Link to={holdingPath(hit.id)} className={rowClasses}>
      <RowIcon name={sectionIcon.holdings} />
      <RowText title={<Highlight text={hit.label} query={query} />} details={details} />
      <Icon name="chevron-right" className="text-fg-muted" />
    </Link>
  );
}

function PostRow({ hit, query }: { hit: PostHit; query: string }) {
  const { formatLocale } = useI18n();
  const user = useCurrentUser();
  const created = parseTimestamp(hit.created_at);
  const details = [
    hit.community_name,
    created ? formatDate(created, formatLocale, user.timezone) : null,
  ]
    .filter(Boolean)
    .join(' · ');
  return (
    <Link to={postPath(hit.id)} className={rowClasses}>
      <RowIcon name={sectionIcon.posts} />
      <RowText title={<Highlight text={hit.title} query={query} />} details={details} />
      <Icon name="chevron-right" className="text-fg-muted" />
    </Link>
  );
}

function UserRow({ hit, query }: { hit: UserHit; query: string }) {
  const { t } = useI18n();
  return (
    <div className={rowClasses}>
      <RowIcon name={sectionIcon.users} />
      <RowText
        title={<Highlight text={hit.display_name} query={query} />}
        details={
          hit.username ? (
            <Highlight text={t('search.user.username', { username: hit.username })} query={query} />
          ) : null
        }
      />
    </div>
  );
}

interface ResultRow {
  key: string;
  node: ReactNode;
}

function sectionRows(section: SearchSection, results: SearchResults, query: string): ResultRow[] {
  switch (section) {
    case 'transactions':
      return results.transactions.map((hit) => ({
        key: hit.id,
        node: <TransactionRow hit={hit} query={query} />,
      }));
    case 'posts':
      return results.posts.map((hit) => ({
        key: hit.id,
        node: <PostRow hit={hit} query={query} />,
      }));
    case 'users':
      return results.users.map((hit) => ({
        key: hit.user_id,
        node: <UserRow hit={hit} query={query} />,
      }));
    case 'ious':
      return results.ious.map((hit) => ({
        key: hit.id,
        node: <IouRow hit={hit} query={query} />,
      }));
    case 'owned_items':
      return results.owned_items.map((hit) => ({
        key: hit.id,
        node: <OwnedItemRow hit={hit} query={query} />,
      }));
    case 'claims':
      return results.claims.map((hit) => ({
        key: hit.id,
        node: <ClaimRow hit={hit} query={query} />,
      }));
    case 'loans':
      return results.loans.map((hit) => ({
        key: hit.id,
        node: <LoanRow hit={hit} query={query} />,
      }));
    case 'cards':
      return results.cards.map((hit) => ({
        key: hit.id,
        node: <CardRow hit={hit} query={query} />,
      }));
    case 'policies':
      return results.policies.map((hit) => ({
        key: hit.id,
        node: <PolicyRow hit={hit} query={query} />,
      }));
    case 'documents':
      return results.documents.map((hit) => ({
        key: hit.id,
        node: <DocumentRow hit={hit} query={query} />,
      }));
    case 'tax_entries':
      return results.tax_entries.map((hit) => ({
        key: hit.id,
        node: <TaxEntryRow hit={hit} query={query} />,
      }));
    case 'holdings':
      return results.holdings.map((hit) => ({
        key: hit.id,
        node: <HoldingRow hit={hit} query={query} />,
      }));
    case 'tracked_products':
      return results.tracked_products.map((hit) => ({
        key: hit.id,
        node: <TrackedProductRow hit={hit} query={query} />,
      }));
    default:
      return results[section].map((hit) => ({
        key: hit.id,
        node: <NamedRow hit={hit} section={section} query={query} />,
      }));
  }
}

interface SearchResultSectionsProps {
  results: SearchResults;
  scope: SearchScope;
  onShowMore: (section: SearchSection) => void;
}

/** Results grouped by type, in a fixed order; empty sections are left out. */
export function SearchResultSections({ results, scope, onShowMore }: SearchResultSectionsProps) {
  const { t } = useI18n();
  return (
    <div className="space-y-6">
      {SEARCH_SECTIONS.filter((section) => results[section].length > 0).map((section) => {
        const count = results[section].length;
        const label = t(scopeLabel[section]);
        const headingId = sectionHeadingId(section);
        const mayHaveMore = scope === 'all' && count >= ALL_SECTIONS_LIMIT;
        return (
          <section
            key={section}
            aria-labelledby={headingId}
            className="rounded-2xl border border-line bg-surface p-5 shadow-card sm:p-6"
          >
            <div className="mb-3 flex flex-wrap items-start justify-between gap-3">
              <div className="min-w-0 space-y-1">
                <h2
                  id={headingId}
                  tabIndex={-1}
                  className="flex items-center gap-2 text-lg font-bold tracking-tight text-fg outline-none"
                >
                  <Icon name={sectionIcon[section]} className="text-fg-muted" />
                  {label}
                </h2>
                <p className="text-sm text-fg-muted">{t('search.results.count', { count })}</p>
              </div>
              {mayHaveMore ? (
                <Button
                  variant="secondary"
                  size="sm"
                  onClick={() => {
                    onShowMore(section);
                  }}
                >
                  {t('search.section.more', { section: label })}
                </Button>
              ) : null}
            </div>
            <VirtualList
              items={sectionRows(section, results, results.query)}
              getKey={(row) => row.key}
              estimateSize={64}
              spacing="none"
              aria-labelledby={headingId}
              renderItem={(row) => row.node}
            />
            {scope === section && count >= ONE_SECTION_LIMIT ? (
              <p className="mt-3 text-sm text-fg-muted">
                {t('search.section.limitReached', { count })}
              </p>
            ) : null}
            {section === 'users' ? (
              <p className="mt-3 text-sm text-fg-muted">
                {t('search.users.connectHint')}{' '}
                <TextLink to={withQuery(paths.friends, { tab: 'find' })}>
                  {t('search.users.findLink')}
                </TextLink>
              </p>
            ) : null}
          </section>
        );
      })}
    </div>
  );
}
