import { keepPreviousData, useQuery } from '@tanstack/react-query';
import { type KeyboardEvent, type RefObject, useEffect, useId, useState } from 'react';
import { FieldError, FieldHelp, FieldLabel } from '@/shared/components/FieldParts';
import { inputClasses } from '@/shared/components/fieldStyles';
import { useT } from '@/shared/i18n/I18nContext';
import { cx } from '@/shared/utils/cx';
import { giftApi } from '../api';
import { giftKeys } from '../keys';
import { relationLabel } from '../labels';
import type { FamilyChoice } from '../familyChoice';
import type { GiftFamily } from '../types';

interface FamilyComboboxProps {
  register: string;
  label: string;
  value: FamilyChoice;
  onChange: (value: FamilyChoice) => void;
  /** Enter with the list closed or after choosing: move on (keyboard-first entry). */
  onEnter?: () => void;
  inputRef?: RefObject<HTMLInputElement | null>;
  help?: string;
  error?: string | undefined;
  /** Focus the field when it first appears (the first field of a keyboard-first screen). */
  focusOnMount?: boolean;
  optional?: boolean;
}

const MAX_OPTIONS = 8;

/**
 * Family autocomplete (ARIA combobox): type to search your private address
 * book; ↑/↓ move through the matches, Enter picks one (or keeps the typed
 * name, which creates a card on the fly), Escape closes the list. Never
 * matched against Montra users.
 */
export function FamilyCombobox({
  register,
  label,
  value,
  onChange,
  onEnter,
  inputRef,
  help,
  error,
  focusOnMount,
  optional,
}: FamilyComboboxProps) {
  const t = useT();
  const id = useId();
  const listId = `${id}-list`;
  const helpId = `${id}-help`;
  const errorId = `${id}-error`;
  const [open, setOpen] = useState(false);
  const [active, setActive] = useState(-1);
  const [query, setQuery] = useState(value.name);
  const q = query.trim();

  useEffect(() => {
    if (focusOnMount) inputRef?.current?.focus();
  }, [focusOnMount, inputRef]);

  useEffect(() => {
    const timer = setTimeout(() => {
      setQuery(value.name);
    }, 120);
    return () => {
      clearTimeout(timer);
    };
  }, [value.name]);

  const matches = useQuery({
    queryKey: [...giftKeys.families(register, q, 'active'), 'combobox'],
    queryFn: ({ signal }) => giftApi.families(register, q, 'active', '', signal),
    enabled: q.length > 0,
    placeholderData: keepPreviousData,
    staleTime: 30_000,
  });
  const families: GiftFamily[] = q ? (matches.data?.items ?? []).slice(0, MAX_OPTIONS) : [];
  const typed = value.name.trim();
  const exact = families.find((f) => f.name.toLowerCase() === typed.toLowerCase());
  const offerCreate = typed !== '' && !exact && value.id === null;
  const options: (GiftFamily | 'create')[] = [
    ...families,
    ...(offerCreate ? (['create'] as const) : []),
  ];
  const showList = open && typed !== '' && options.length > 0;

  const choose = (option: GiftFamily | 'create') => {
    if (option === 'create') onChange({ id: null, name: typed });
    else onChange({ id: option.id, name: option.name });
    setOpen(false);
    setActive(-1);
  };

  const onKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
    switch (event.key) {
      case 'ArrowDown':
        event.preventDefault();
        setOpen(true);
        setActive((i) => (options.length === 0 ? -1 : (i + 1) % options.length));
        break;
      case 'ArrowUp':
        event.preventDefault();
        setOpen(true);
        setActive((i) => (options.length === 0 ? -1 : (i <= 0 ? options.length : i) - 1));
        break;
      case 'Escape':
        if (showList) {
          event.preventDefault();
          setOpen(false);
          setActive(-1);
        }
        break;
      case 'Enter': {
        event.preventDefault();
        const option = showList && active >= 0 ? options[active] : undefined;
        if (option) choose(option);
        else if (value.id === null && exact) choose(exact);
        else setOpen(false);
        if (typed !== '') onEnter?.();
        break;
      }
      default:
        break;
    }
  };

  const describedBy = [help ? helpId : null, error ? errorId : null].filter(Boolean).join(' ');
  return (
    <div className="relative space-y-1.5">
      <FieldLabel htmlFor={id} optional={optional}>
        {label}
      </FieldLabel>
      <input
        ref={inputRef}
        id={id}
        type="text"
        role="combobox"
        autoComplete="off"
        spellCheck={false}
        aria-expanded={showList}
        aria-controls={listId}
        aria-autocomplete="list"
        aria-activedescendant={showList && active >= 0 ? `${id}-opt-${active}` : undefined}
        aria-invalid={error ? true : undefined}
        aria-describedby={describedBy || undefined}
        aria-required={optional ? undefined : true}
        className={cx(inputClasses)}
        value={value.name}
        onChange={(event) => {
          onChange({ id: null, name: event.target.value });
          setOpen(true);
          setActive(-1);
        }}
        onBlur={() => {
          setOpen(false);
        }}
        onKeyDown={onKeyDown}
      />
      <div
        id={listId}
        role="listbox"
        aria-label={label}
        hidden={!showList}
        className="absolute z-20 mt-1 max-h-72 w-full overflow-auto rounded-md border border-line bg-surface shadow-overlay"
      >
        {options.map((option, index) => (
          <div
            key={option === 'create' ? 'create' : option.id}
            id={`${id}-opt-${index}`}
            role="option"
            tabIndex={-1}
            aria-selected={index === active}
            className={cx(
              'cursor-pointer px-3 py-2 text-sm text-fg',
              index === active && 'bg-surface-muted',
            )}
            onMouseDown={(event) => {
              event.preventDefault();
              choose(option);
              onEnter?.();
            }}
          >
            {option === 'create' ? (
              t('gifts.family.createNamed', { name: typed })
            ) : (
              <>
                <span className="font-medium">{option.name}</span>
                {option.city || option.relation ? (
                  <span className="text-fg-muted">
                    {' · '}
                    {[option.relation ? t(relationLabel[option.relation]) : null, option.city]
                      .filter(Boolean)
                      .join(' · ')}
                  </span>
                ) : null}
              </>
            )}
          </div>
        ))}
      </div>
      {help ? <FieldHelp id={helpId}>{help}</FieldHelp> : null}
      {error ? <FieldError id={errorId}>{error}</FieldError> : null}
      {value.id === null && typed !== '' && !exact && !showList ? (
        <p className="text-sm text-fg-muted">{t('gifts.family.willCreate')}</p>
      ) : null}
    </div>
  );
}
