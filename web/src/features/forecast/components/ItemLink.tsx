import { Link } from 'react-router';

/**
 * An item's label, linked to its source record when the API names one.
 * Links are server paths built from IDs only; anything else is shown as text.
 */
export function ItemLink({ label, link }: { label: string; link?: string | undefined }) {
  if (link && link.startsWith('/') && !link.startsWith('//')) {
    return (
      <Link
        to={link}
        className="font-semibold break-words text-fg underline-offset-4 hover:underline"
      >
        {label}
      </Link>
    );
  }
  return <span className="font-semibold break-words text-fg">{label}</span>;
}
