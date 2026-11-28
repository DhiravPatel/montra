import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/kitty/application/kitty_providers.dart';
import 'package:montra_mobile/features/kitty/domain/kitty_display.dart';
import 'package:montra_mobile/features/people/presentation/people_pickers.dart';

/// Money with only its exact decimal [amount] known (from error params or
/// a typed value), for display.
Money kittyMoney(String amount, String currency) =>
    Money(amount: amount, amountMinor: 0, currency: currency);

/// [money] without its sign (positions are told in words).
Money unsignedMoney(Money money) => money.amount.startsWith('-')
    ? Money(
        amount: money.amount.substring(1),
        amountMinor: -money.amountMinor,
        currency: money.currency,
      )
    : money;

/// The user's own position in words: what the kitty owes them, what they
/// owe it, or even.
String myPositionText(AppLocalizations l10n, String amount, int minor) =>
    minor > 0
    ? l10n.ktKittyOwesYou(amount)
    : minor < 0
    ? l10n.ktYouOweKitty(amount)
    : l10n.ktEven;

/// Another member's position in words.
String memberPositionText(AppLocalizations l10n, String amount, int minor) =>
    minor > 0
    ? l10n.ktKittyOwesThem(amount)
    : minor < 0
    ? l10n.ktTheyOweKitty(amount)
    : l10n.ktEven;

/// Runs [task] on kitty [kittyId] and tells the user how it went: [success]
/// as a snack, or the error; a stale version, a changed state or a record
/// that is gone reloads the kitty. Returns whether it succeeded.
Future<bool> runKittyAction(
  BuildContext context,
  WidgetRef ref,
  String kittyId,
  Future<void> Function() task, {
  required String success,
}) async {
  final AppLocalizations l10n = context.l10n;
  try {
    await task();
    if (context.mounted) {
      showSnack(context, success);
    }
    return true;
  } on ApiException catch (error) {
    final bool stale =
        error.code == ErrorObjectCode.versionConflict ||
        error.code == ErrorObjectCode.conflict ||
        error.code == ErrorObjectCode.notFound;
    if (stale) {
      ref.invalidate(kittyDetailProvider(kittyId));
    }
    if (context.mounted) {
      showSnack(
        context,
        error.code == ErrorObjectCode.versionConflict
            ? l10n.versionConflictReloaded
            : kittyError(l10n, error),
      );
    }
  } on Object catch (error) {
    if (context.mounted) {
      showSnack(context, kittyError(l10n, error));
    }
  }
  return false;
}

/// Confirmed contributions against pledges as a bar with its words (the
/// bar is never the only signal).
class KittyProgress extends ConsumerWidget {
  /// Creates the bar.
  const KittyProgress({
    required this.confirmed,
    required this.pledged,
    required this.paidCount,
    required this.pledgedCount,
    super.key,
  });

  /// Confirmed contributions.
  final Money confirmed;

  /// Total pledges.
  final Money pledged;

  /// Members whose confirmed contributions cover their pledges.
  final int paidCount;

  /// Members with a pledge.
  final int pledgedCount;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String words = l10n.ktConfirmedOfPledged(
      formatMoney(context, ref, confirmed),
      formatMoney(context, ref, pledged),
    );
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        Text(words, style: theme.textTheme.bodyMedium),
        const SizedBox(height: Insets.xs),
        ExcludeSemantics(
          child: ClipRRect(
            borderRadius: BorderRadius.circular(999),
            child: LinearProgressIndicator(
              value: kittyProgress(confirmed, pledged),
              minHeight: 8,
              backgroundColor: theme.colorScheme.surfaceContainerHighest,
            ),
          ),
        ),
        if (pledgedCount > 0) ...<Widget>[
          const SizedBox(height: Insets.xs),
          Text(
            l10n.ktPaidCount(paidCount, pledgedCount),
            style: theme.textTheme.bodySmall?.copyWith(
              color: theme.colorScheme.onSurfaceVariant,
            ),
          ),
        ],
      ],
    );
  }
}

/// A kitty's state as a chip.
class KittyStateChip extends StatelessWidget {
  /// Creates the chip for wire [state].
  const KittyStateChip(this.state, {super.key});

  /// The state (wire value).
  final String state;

  @override
  Widget build(BuildContext context) {
    final (String text, StatusTone tone, IconData icon) = kittyStateLabel(
      context.l10n,
      state,
    );
    return StatusLabel(text: text, tone: tone, icon: icon);
  }
}

/// A kitty card: name, state, holder, cash on hand and the collection
/// progress ("3 of 6 have paid", never who).
class KittyCard extends ConsumerWidget {
  /// Creates the card.
  const KittyCard({
    required this.kitty,
    required this.onTap,
    this.nested = false,
    super.key,
  });

  /// The kitty.
  final KittyDto kitty;

  /// Inside another card: a filled tile without its own border.
  final bool nested;

  /// Opens the kitty.
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final KittyDto k = kitty;
    final String holder = kittyPersonName(l10n, k.holder);
    return Card(
      margin: const EdgeInsets.symmetric(vertical: Insets.xs),
      color: nested ? theme.colorScheme.surfaceContainer : null,
      shape: nested
          ? RoundedRectangleBorder(borderRadius: BorderRadius.circular(16))
          : null,
      child: InkWell(
        onTap: onTap,
        child: Padding(
          padding: const EdgeInsets.all(Insets.md),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Wrap(
                spacing: Insets.sm,
                runSpacing: Insets.xs,
                crossAxisAlignment: WrapCrossAlignment.center,
                children: <Widget>[
                  Semantics(
                    header: true,
                    child: Text(k.name, style: theme.textTheme.titleMedium),
                  ),
                  KittyStateChip(k.state.json),
                  if (k.lowBalance)
                    StatusLabel(
                      text: l10n.ktLowBalance,
                      tone: StatusTone.caution,
                      icon: Icons.trending_down,
                    ),
                  if (k.toConfirm > 0)
                    StatusLabel(
                      text: l10n.ktToConfirmCount(k.toConfirm),
                      tone: StatusTone.caution,
                      icon: Icons.inbox_outlined,
                    ),
                ],
              ),
              const SizedBox(height: Insets.sm),
              Row(
                children: <Widget>[
                  InitialsAvatar(name: holder, size: 28),
                  const SizedBox(width: Insets.sm),
                  Expanded(
                    child: Text(
                      k.myRole == KittyDtoMyRole.holder
                          ? l10n.ktHeldByYou
                          : l10n.ktHeldBy(holder),
                    ),
                  ),
                ],
              ),
              const SizedBox(height: Insets.sm),
              Wrap(
                spacing: Insets.sm,
                crossAxisAlignment: WrapCrossAlignment.center,
                children: <Widget>[
                  Text(
                    '${l10n.ktCashOnHand}:',
                    style: theme.textTheme.bodyMedium?.copyWith(
                      color: theme.colorScheme.onSurfaceVariant,
                    ),
                  ),
                  MoneyText(
                    k.cashOnHand,
                    label: l10n.ktCashOnHand,
                    style: theme.textTheme.titleMedium,
                  ),
                ],
              ),
              const SizedBox(height: Insets.sm),
              KittyProgress(
                confirmed: k.confirmed,
                pledged: k.pledged,
                paidCount: k.paidCount,
                pledgedCount: k.pledgedCount,
              ),
            ],
          ),
        ),
      ),
    );
  }
}

/// A small "Paid from kitty" badge (with the kitty's name).
class KittyBadge extends StatelessWidget {
  /// Creates the badge for kitty [name].
  const KittyBadge({required this.name, super.key});

  /// The kitty's name.
  final String name;

  @override
  Widget build(BuildContext context) => StatusLabel(
    text: context.l10n.ktPaidFromKittyNamed(name),
    icon: Icons.savings_outlined,
  );
}

/// Asks for a short text (a reason or a note). Returns the trimmed text
/// (possibly empty), or null when cancelled. With [required] the confirm
/// button waits for some text.
Future<String?> showKittyTextDialog(
  BuildContext context, {
  required String title,
  required String label,
  required String confirmLabel,
  String? body,
  String initial = '',
  int maxLength = 500,
  bool required = false,
  bool destructive = false,
}) => showDialog<String>(
  context: context,
  builder: (BuildContext dialogContext) => _TextDialog(
    title: title,
    label: label,
    confirmLabel: confirmLabel,
    body: body,
    initial: initial,
    maxLength: maxLength,
    required: required,
    destructive: destructive,
  ),
);

class _TextDialog extends StatefulWidget {
  const _TextDialog({
    required this.title,
    required this.label,
    required this.confirmLabel,
    required this.body,
    required this.initial,
    required this.maxLength,
    required this.required,
    required this.destructive,
  });

  final String title;
  final String label;
  final String confirmLabel;
  final String? body;
  final String initial;
  final int maxLength;
  final bool required;
  final bool destructive;

  @override
  State<_TextDialog> createState() => _TextDialogState();
}

class _TextDialogState extends State<_TextDialog> {
  late final TextEditingController _text = TextEditingController(
    text: widget.initial,
  );

  @override
  void dispose() {
    _text.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final ColorScheme scheme = Theme.of(context).colorScheme;
    final bool ready = !widget.required || _text.text.trim().isNotEmpty;
    return AlertDialog(
      title: Text(widget.title),
      scrollable: true,
      content: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          if (widget.body case final String body) ...<Widget>[
            Text(body),
            const SizedBox(height: Insets.md),
          ],
          TextField(
            controller: _text,
            autofocus: true,
            maxLength: widget.maxLength,
            minLines: 1,
            maxLines: 4,
            onChanged: (_) => setState(() {}),
            decoration: InputDecoration(labelText: widget.label),
          ),
        ],
      ),
      actions: <Widget>[
        TextButton(
          onPressed: () => Navigator.of(context).pop(),
          child: Text(context.l10n.actionCancel),
        ),
        FilledButton(
          style: widget.destructive
              ? FilledButton.styleFrom(
                  backgroundColor: scheme.error,
                  foregroundColor: scheme.onError,
                )
              : null,
          onPressed: ready
              ? () => Navigator.of(context).pop(_text.text.trim())
              : null,
          child: Text(widget.confirmLabel),
        ),
      ],
    );
  }
}

/// The permission-denied state of a kitty screen: the kitty exists and the
/// user may see it, but may not do this here now ([message] says why).
/// A kitty the user may not see at all is [KittyNotFound] instead (the API
/// answers "not found", never "forbidden").
class KittyPermissionDenied extends StatelessWidget {
  /// Creates the view with [message].
  const KittyPermissionDenied({required this.message, super.key});

  /// Why the user may not do this now.
  final String message;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return MessageStateView(
      icon: Icons.lock_outline,
      title: l10n.ktDeniedTitle,
      body: message,
      action: Navigator.of(context).canPop()
          ? OutlinedButton.icon(
              onPressed: () => Navigator.of(context).maybePop(),
              icon: const Icon(Icons.arrow_back),
              label: Text(l10n.ktBackToKitty),
            )
          : null,
    );
  }
}

/// The not-found state of a kitty screen: the kitty is gone or the user may
/// not see it (no longer in its group, or someone else's draft).
class KittyNotFound extends StatelessWidget {
  /// Creates the view; [groupId] offers the way back to the group's kitties.
  const KittyNotFound({this.groupId, super.key});

  /// The group the kitty was in, when known.
  final String? groupId;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String? g = groupId;
    return MessageStateView(
      icon: Icons.search_off_outlined,
      title: l10n.ktNotFoundTitle,
      body: l10n.ktNotFoundBody,
      action: g == null
          ? null
          : OutlinedButton.icon(
              onPressed: () =>
                  GoRouter.of(context).go(AppRoutes.groupKitties(g)),
              icon: const Icon(Icons.arrow_back),
              label: Text(l10n.ktBackToKitties),
            ),
    );
  }
}

/// A kitty screen's load error: not found for a kitty that is gone or
/// hidden, the shared error state (offline, permission, generic) otherwise.
class KittyLoadError extends StatelessWidget {
  /// Creates the view for [error].
  const KittyLoadError({
    required this.error,
    required this.onRetry,
    this.groupId,
    super.key,
  });

  /// The failure.
  final Object error;

  /// Loads again.
  final VoidCallback onRetry;

  /// The kitty's group, when known.
  final String? groupId;

  @override
  Widget build(BuildContext context) {
    final Object e = error;
    if (e is ApiException && e.code == ErrorObjectCode.notFound) {
      return KittyNotFound(groupId: groupId);
    }
    return ErrorStateView(error: e, onRetry: onRetry);
  }
}

/// A loaded kitty: [AsyncValueView] with the kitty's own not-found state.
class KittyAsyncView extends StatelessWidget {
  /// Creates the view.
  const KittyAsyncView({
    required this.value,
    required this.data,
    required this.onRetry,
    this.groupId,
    super.key,
  });

  /// The kitty as loaded.
  final AsyncValue<KittyDetailDto> value;

  /// Builds the loaded kitty.
  final Widget Function(KittyDetailDto kitty) data;

  /// Loads again.
  final VoidCallback onRetry;

  /// The kitty's group (the way back from "not found").
  final String? groupId;

  @override
  Widget build(BuildContext context) {
    final AsyncValue<KittyDetailDto> v = value;
    if (v is AsyncError<KittyDetailDto> && !v.isLoading) {
      return KittyLoadError(error: v.error, onRetry: onRetry, groupId: groupId);
    }
    return AsyncValueView<KittyDetailDto>(
      value: v,
      onRetry: onRetry,
      data: data,
    );
  }
}

/// A rate the person typed (group-currency units per 1 kitty unit) as the
/// API's exact decimal, or null when it is not a positive decimal with at
/// most 12 places. A comma is read as the decimal mark.
String? kittyRate(String raw) {
  final String text = raw.trim().replaceAll(',', '.');
  final RegExpMatch? m = RegExp(r'^(\d+)(?:\.(\d{1,12}))?$').firstMatch(text);
  if (m == null) {
    return null;
  }
  final String whole = m.group(1)!.replaceFirst(RegExp(r'^0+(?=\d)'), '');
  final String fraction = (m.group(2) ?? '').replaceFirst(RegExp(r'0+$'), '');
  if (RegExp(r'^0*$').hasMatch(whole + fraction)) {
    return null;
  }
  return fraction.isEmpty ? whole : '$whole.$fraction';
}

/// Asks for the rate before money leaves a kitty in another currency than
/// the group ([from] the kitty's, [to] the group's). Montra's current rate
/// prefills it, disclosed; the person may type their own. Returns the
/// exact rate, or null when cancelled.
Future<String?> showKittyRateDialog(
  BuildContext context, {
  required String title,
  required String body,
  required String confirmLabel,
  required String from,
  required String to,
}) => showDialog<String>(
  context: context,
  builder: (BuildContext context) => _KittyRateDialog(
    title: title,
    body: body,
    confirmLabel: confirmLabel,
    from: from,
    to: to,
  ),
);

class _KittyRateDialog extends ConsumerStatefulWidget {
  const _KittyRateDialog({
    required this.title,
    required this.body,
    required this.confirmLabel,
    required this.from,
    required this.to,
  });

  final String title;
  final String body;
  final String confirmLabel;
  final String from;
  final String to;

  @override
  ConsumerState<_KittyRateDialog> createState() => _KittyRateDialogState();
}

class _KittyRateDialogState extends ConsumerState<_KittyRateDialog> {
  final TextEditingController _rate = TextEditingController();
  bool _prefilled = false;
  String? _error;

  @override
  void dispose() {
    _rate.dispose();
    super.dispose();
  }

  void _submit() {
    final String? rate = kittyRate(_rate.text);
    if (rate == null) {
      setState(() => _error = context.l10n.ktRateInvalid);
      return;
    }
    Navigator.of(context).pop(rate);
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<Rate?> montra = ref.watch(
      kittyMontraRateProvider((widget.from, widget.to)),
    );
    final Rate? suggested = montra.value;
    if (suggested != null && !_prefilled) {
      // Prefill once; never overwrite what the person typed (or cleared).
      _prefilled = true;
      if (_rate.text.isEmpty) {
        _rate.text = suggested.rate;
      }
    }
    final String note = montra.isLoading
        ? l10n.ktFxRateLooking
        : suggested == null
        ? l10n.ktFxRateNone(widget.from, widget.to)
        : l10n.ktFxRateMontra(suggested.rate, widget.to, widget.from);
    return AlertDialog(
      title: Text(widget.title),
      scrollable: true,
      content: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          Text(widget.body),
          const SizedBox(height: Insets.md),
          TextField(
            controller: _rate,
            autofocus: true,
            keyboardType: const TextInputType.numberWithOptions(decimal: true),
            onChanged: (_) {
              if (_error != null) {
                setState(() => _error = null);
              }
            },
            onSubmitted: (_) => _submit(),
            decoration: InputDecoration(
              labelText: l10n.ktFxRateLabel(widget.to, widget.from),
              helperText: l10n.ktFxRateHelp(widget.from, widget.to),
              helperMaxLines: 3,
              errorText: _error,
            ),
          ),
          const SizedBox(height: Insets.sm),
          Semantics(
            liveRegion: true,
            child: Text(note, style: Theme.of(context).textTheme.bodySmall),
          ),
        ],
      ),
      actions: <Widget>[
        TextButton(
          onPressed: () => Navigator.of(context).pop(),
          child: Text(l10n.actionCancel),
        ),
        FilledButton(onPressed: _submit, child: Text(widget.confirmLabel)),
      ],
    );
  }
}
