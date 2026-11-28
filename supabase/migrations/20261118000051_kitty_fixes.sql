-- Kitty fixes (docs/PENDING_FEATURE.md §1, ADR-055, ADR-056,
-- docs/FEATURES.md §3.36).
--
-- 1. Close rounds for donate/treat. A donate/treat close waits for every
--    member's approval; now any member may decline it (the close plan goes
--    back to rule selection) and the holder or an admin may choose another
--    rule while it waits. Each frozen plan is a new round
--    (kitties.close_round); kitty_close_approvals keeps every answer of
--    every round (decision approved or declined) and stays append-only, so
--    its primary key gains the round.
-- 2. Donate/treat in a kitty whose currency is not the group currency: the
--    treat is recorded as a group expense in the group currency at a rate
--    the person who closes enters (kitties.treat_fx_rate, disclosed to every
--    member before they approve).
-- 3. Moving a position into group balances from a kitty in another
--    currency: group balances are in the group currency, so the move keeps
--    the kitty amount and the rate the member confirmed
--    (kitty_position_moves.original_amount_minor, original_currency,
--    fx_rate, fx_rate_source manual, fx_rate_at); amount_minor and currency
--    stay the group-currency figures balances read.
-- 4. Settlements resolved because the counterparty deleted their account
--    (ADR-056): kitty_settlements.resolution = 'counterparty_deleted' marks
--    a settlement the system confirmed (a payment reported before the
--    deletion stands) or waived (the claim lapsed).
--
-- Idempotent and forward-only.
set local search_path = montra, extensions, public;

---------------------------------------------------------------------------
-- 1. Close rounds and treat decisions
---------------------------------------------------------------------------
alter table kitties add column if not exists close_round integer not null default 1;
alter table kitty_close_approvals add column if not exists close_round integer not null default 1;
alter table kitty_close_approvals add column if not exists decision text not null default 'approved';
do $$
begin
  if not exists (select 1 from pg_constraint where conname = 'kitties_close_round_positive') then
    alter table montra.kitties add constraint kitties_close_round_positive check (close_round >= 1);
  end if;
  if not exists (select 1 from pg_constraint where conname = 'kitty_close_approvals_decision_check') then
    alter table montra.kitty_close_approvals add constraint kitty_close_approvals_decision_check
      check (decision in ('approved','declined'));
  end if;
  -- One answer per member per round (the round joins the key).
  if exists (select 1 from pg_constraint c join pg_attribute a on a.attrelid = c.conrelid and a.attnum = any (c.conkey)
             where c.conrelid = 'montra.kitty_close_approvals'::regclass and c.contype = 'p'
             group by c.oid having not bool_or(a.attname = 'close_round')) then
    alter table montra.kitty_close_approvals drop constraint kitty_close_approvals_pkey;
    alter table montra.kitty_close_approvals add constraint kitty_close_approvals_pkey primary key (kitty_id, close_round, user_id);
  end if;
end $$;
comment on column kitties.close_round is
  'Which frozen close plan is current: a donate/treat that a member declined, or a rule the holder or an admin changed while closing, starts a new round.';
comment on column kitty_close_approvals.close_round is 'The close round (kitties.close_round) this answer belongs to.';
comment on column kitty_close_approvals.decision is
  'approved, or declined (the close plan went back to rule selection). Every answer of every round is kept.';
comment on table kitty_close_approvals is
  'Answers to a "donate or treat" close: the leftover is spent on one recorded group expense once every member approves; one decline sends the plan back to rule selection.';

---------------------------------------------------------------------------
-- 2. Donate/treat rate (foreign-currency kitty)
---------------------------------------------------------------------------
alter table kitties add column if not exists treat_fx_rate numeric(30,12);
alter table kitties add column if not exists treat_fx_rate_at timestamptz;
do $$
begin
  if not exists (select 1 from pg_constraint where conname = 'kitties_treat_fx_rate') then
    alter table montra.kitties add constraint kitties_treat_fx_rate
      check ((treat_fx_rate is null or treat_fx_rate > 0) and ((treat_fx_rate is null) = (treat_fx_rate_at is null)));
  end if;
end $$;
comment on column kitties.treat_fx_rate is
  'Donate/treat in a kitty whose currency differs from the group currency: group-currency units per kitty-currency unit, entered by the person who closed it and shown to every member before they approve (source manual).';

---------------------------------------------------------------------------
-- 3. Position moves from a kitty in another currency
---------------------------------------------------------------------------
alter table kitty_position_moves add column if not exists original_amount_minor bigint;
alter table kitty_position_moves add column if not exists original_currency text references currencies(code);
alter table kitty_position_moves add column if not exists fx_rate numeric(30,12);
alter table kitty_position_moves add column if not exists fx_rate_source text;
alter table kitty_position_moves add column if not exists fx_rate_at timestamptz;
do $$
begin
  if not exists (select 1 from pg_constraint where conname = 'kitty_position_moves_fx') then
    alter table montra.kitty_position_moves add constraint kitty_position_moves_fx check (
      (original_amount_minor is null) = (original_currency is null)
      and (original_amount_minor is null) = (fx_rate is null)
      and (fx_rate is null) = (fx_rate_source is null)
      and (fx_rate is null) = (fx_rate_at is null)
      and (fx_rate is null or fx_rate > 0)
      and (fx_rate_source is null or fx_rate_source in ('manual'))
      and (original_amount_minor is null or (original_amount_minor <> 0 and abs(original_amount_minor) <= 1000000000000000
        and sign(original_amount_minor) = sign(amount_minor))));
  end if;
end $$;
comment on column kitty_position_moves.original_amount_minor is
  'A kitty in another currency: the amount in the kitty currency (signed like amount_minor), converted at fx_rate into amount_minor in the group currency.';
comment on column kitty_position_moves.fx_rate is
  'Group-currency units per kitty-currency unit, confirmed by the member who moved (fx_rate_source manual), disclosed in the kitty history.';

---------------------------------------------------------------------------
-- 4. Settlements resolved because the counterparty deleted their account
---------------------------------------------------------------------------
alter table kitty_settlements add column if not exists resolution text;
do $$
begin
  if not exists (select 1 from pg_constraint where conname = 'kitty_settlements_resolution_check') then
    alter table montra.kitty_settlements add constraint kitty_settlements_resolution_check
      check (resolution is null or (resolution = 'counterparty_deleted' and status in ('confirmed','waived')));
  end if;
end $$;
comment on column kitty_settlements.resolution is
  'counterparty_deleted: the person who had to confirm deleted their account and Montra resolved it (ADR-056): a payment reported before the deletion is confirmed, anything else is waived.';
