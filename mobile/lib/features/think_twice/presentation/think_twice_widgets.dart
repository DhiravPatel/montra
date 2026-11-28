import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:intl/intl.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/think_twice/application/think_twice_providers.dart';
import 'package:montra_mobile/features/think_twice/domain/think_twice_display.dart';

/// "Fri, 21 Nov 2026, 6:45 pm": when a decision is due.
String decideAtText(DateTime instant, String locale) {
  final DateTime local = instant.toLocal();
  return '${DateFormat.E(locale).format(local)}, '
      '${formatDateTime(local, locale: locale)}';
}

/// [AsyncValueView] with Think Twice's "not found" state: an item or
/// question that was removed, withdrawn or is not the user's answers
/// `NOT_FOUND` (never "forbidden"), and is shown as such.
class ThinkTwiceValueView<T> extends StatelessWidget {
  /// Creates the view.
  const ThinkTwiceValueView({
    required this.value,
    required this.data,
    required this.onRetry,
    this.notFoundTitle,
    this.notFoundBody,
    this.loadingLabel,
    super.key,
  });

  /// The value.
  final AsyncValue<T> value;

  /// Builds the data state.
  final Widget Function(T data) data;

  /// Retries after an error.
  final VoidCallback onRetry;

  /// Title of the not-found state.
  final String? notFoundTitle;

  /// Body of the not-found state.
  final String? notFoundBody;

  /// Loading label.
  final String? loadingLabel;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final Object? error = value.error;
    if (value.hasError &&
        !value.isLoading &&
        error is ApiException &&
        error.code == ErrorObjectCode.notFound) {
      return MessageStateView(
        icon: Icons.search_off_outlined,
        title: notFoundTitle ?? l10n.ttNotFoundTitle,
        body: notFoundBody ?? l10n.ttNotFoundBody,
      );
    }
    return AsyncValueView<T>(
      value: value,
      data: data,
      onRetry: onRetry,
      loadingLabel: loadingLabel,
    );
  }
}

/// "Decide in 2 d 5 h", refreshed every minute (text only: nothing moves,
/// so reduced motion needs nothing special). Says "Ready to decide" once
/// the wait has ended.
class WaitCountdown extends ConsumerStatefulWidget {
  /// Creates the countdown to [endsAt].
  const WaitCountdown({required this.endsAt, this.style, super.key});

  /// When the wait ends.
  final DateTime endsAt;

  /// Text style.
  final TextStyle? style;

  @override
  ConsumerState<WaitCountdown> createState() => _WaitCountdownState();
}

class _WaitCountdownState extends ConsumerState<WaitCountdown> {
  Timer? _timer;

  @override
  void initState() {
    super.initState();
    _timer = Timer.periodic(const Duration(minutes: 1), (_) {
      if (mounted) {
        setState(() {});
      }
    });
  }

  @override
  void dispose() {
    _timer?.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final DateTime now = ref.watch(thinkTwiceClockProvider)();
    final String? left = timeLeftText(l10n, widget.endsAt, now);
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: <Widget>[
        ExcludeSemantics(
          child: Icon(
            left == null ? Icons.how_to_vote_outlined : Icons.timer_outlined,
            size: 18,
          ),
        ),
        const SizedBox(width: Insets.xs),
        Flexible(
          child: Text(
            left == null ? l10n.ttReadyNow : l10n.ttDecideIn(left),
            style: widget.style,
          ),
        ),
      ],
    );
  }
}

/// "↓ ₹1,200 since you added it" (nothing when the price is the same). The
/// arrow is decorative; the words carry the direction for screen readers.
class PriceChangeText extends ConsumerWidget {
  /// Creates the text for [change] (price now − price when added).
  const PriceChangeText(this.change, {this.showSame = false, super.key});

  /// The change.
  final Money change;

  /// Whether to say "Same price as when you added it" for no change.
  final bool showSame;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final int minor = change.amountMinor;
    if (minor == 0) {
      return showSame
          ? Text(l10n.ttPriceSame, style: Theme.of(context).textTheme.bodySmall)
          : const SizedBox.shrink();
    }
    final String amount = formatMoney(context, ref, absoluteMoney(change));
    final bool down = minor < 0;
    final StatusColors colors = StatusColors.of(context);
    return Text(
      down ? l10n.ttPriceDown(amount) : l10n.ttPriceUp(amount),
      semanticsLabel: down
          ? l10n.ttPriceDownSemantics(amount)
          : l10n.ttPriceUpSemantics(amount),
      style: Theme.of(context).textTheme.bodyMedium
          ?.copyWith(color: down ? colors.success : null),
    );
  }
}

/// One item in the list: name, status, price, the price change and the
/// countdown (or what was decided).
class ThinkTwiceItemCard extends StatelessWidget {
  /// Creates the card.
  const ThinkTwiceItemCard({
    required this.item,
    required this.onTap,
    super.key,
  });

  /// The item.
  final WishlistItem item;

  /// Opens it.
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = Localizations.localeOf(context).toString();
    final ThinkTwiceStatus status = ThinkTwiceStatus.of(item.status.json);
    final Money? kept = item.kept;
    final WishlistReview? review = item.review;
    return Card(
      margin: const EdgeInsets.symmetric(
        horizontal: Insets.md,
        vertical: Insets.xs,
      ),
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
                  Text(item.name, style: theme.textTheme.titleMedium),
                  StatusLabel(
                    text: thinkTwiceStatusLabel(l10n, status),
                    tone: thinkTwiceStatusTone(status),
                    icon: thinkTwiceStatusIcon(status),
                  ),
                  if (item.impulse)
                    StatusLabel(
                      text: l10n.ttImpulse,
                      icon: Icons.bolt_outlined,
                      tone: StatusTone.caution,
                    ),
                ],
              ),
              const SizedBox(height: Insets.xs),
              MoneyText(
                item.price,
                label: l10n.ttPriceNow,
                style: theme.textTheme.titleMedium,
              ),
              PriceChangeText(item.priceChange),
              const SizedBox(height: Insets.xs),
              if (status == ThinkTwiceStatus.waiting)
                WaitCountdown(endsAt: item.waitEndsAt)
              else if (status == ThinkTwiceStatus.readyToDecide)
                Text(l10n.ttReadyNow, style: theme.textTheme.bodyMedium)
              else if (status == ThinkTwiceStatus.skipped && kept != null)
                Text(
                  l10n.ttKeptAmount(formatMoneyText(kept, locale)),
                  style: theme.textTheme.bodyMedium,
                )
              else if (status.isBought && item.boughtAt != null)
                Text(
                  review == null
                      ? l10n.ttBoughtOn(
                          LocalDates.displayDay(
                            item.boughtAt!.toLocal(),
                            locale: locale,
                          ),
                        )
                      : l10n.ttReviewed(
                          reviewAnswerLabel(l10n, review.answer.json),
                        ),
                  style: theme.textTheme.bodyMedium,
                ),
              // The matching job found expenses that may be this purchase:
              // the item page lists them to link.
              if (item.possiblePurchases > 0 &&
                  item.linkedTransactionId == null)
                Padding(
                  padding: const EdgeInsets.only(top: Insets.xs),
                  child: StatusLabel(
                    text: l10n.ttPossiblePurchase(item.possiblePurchases),
                    icon: Icons.manage_search,
                    tone: StatusTone.caution,
                  ),
                ),
            ],
          ),
        ),
      ),
    );
  }
}

/// An item's photo, with a retry when it could not be loaded.
class WishlistPhoto extends ConsumerWidget {
  /// Creates the photo of file [fileId].
  const WishlistPhoto({required this.fileId, this.height = 200, super.key});

  /// The photo's file.
  final String fileId;

  /// Box height.
  final double height;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<Uint8List> bytes = ref.watch(
      wishlistPhotoProvider(fileId),
    );
    final Uint8List? data = bytes.value;
    return SizedBox(
      height: height,
      width: double.infinity,
      child: data != null
          ? Semantics(
              image: true,
              label: l10n.ttPhotoLabel,
              child: ClipRRect(
                borderRadius: BorderRadius.circular(16),
                child: Image.memory(data, fit: BoxFit.contain),
              ),
            )
          : bytes.hasError
          ? Center(
              child: TextButton.icon(
                onPressed: () => ref.invalidate(wishlistPhotoProvider(fileId)),
                icon: const Icon(Icons.refresh),
                label: Text(l10n.ttPhotoRetry),
              ),
            )
          : Center(
              child: Semantics(
                label: l10n.ttPhotoLoading,
                child: const CircularProgressIndicator(),
              ),
            ),
    );
  }
}

/// Chooses a wait: quick choices (1, 3, 7, 14, 30 and 90 days) or a number
/// of hours or days. Reports the wait in hours, or null while the typed
/// value is not a valid wait (1 hour to 1 year).
class WaitChooser extends StatefulWidget {
  /// Creates the chooser.
  const WaitChooser({
    required this.onChanged,
    this.initialHours,
    this.label,
    super.key,
  });

  /// The new wait in hours (null when invalid).
  final ValueChanged<int?> onChanged;

  /// The wait shown first.
  final int? initialHours;

  /// Label of the custom field.
  final String? label;

  @override
  State<WaitChooser> createState() => _WaitChooserState();
}

class _WaitChooserState extends State<WaitChooser> {
  final TextEditingController _amount = TextEditingController();
  bool _days = true;

  @override
  void initState() {
    super.initState();
    final int? h = widget.initialHours;
    if (h != null) {
      _set(h);
    }
  }

  @override
  void dispose() {
    _amount.dispose();
    super.dispose();
  }

  void _set(int hours) {
    _days = hours % 24 == 0;
    _amount.text = '${_days ? hours ~/ 24 : hours}';
  }

  int? get _hours {
    final int? n = int.tryParse(_amount.text.trim());
    if (n == null || n <= 0) {
      return null;
    }
    final int hours = _days ? n * 24 : n;
    return hours > maxWaitHours ? null : hours;
  }

  void _changed() {
    setState(() {});
    widget.onChanged(_hours);
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final int? hours = _hours;
    final bool invalid = _amount.text.trim().isNotEmpty && hours == null;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        Semantics(
          container: true,
          label: l10n.ttWaitQuickChoices,
          child: Wrap(
            spacing: Insets.sm,
            runSpacing: Insets.xs,
            children: <Widget>[
              for (final int preset in waitPresetHours)
                ChoiceChip(
                  label: Text(waitText(l10n, preset)),
                  selected: hours == preset,
                  onSelected: (_) {
                    _set(preset);
                    _changed();
                  },
                ),
            ],
          ),
        ),
        const SizedBox(height: Insets.sm),
        Wrap(
          spacing: Insets.sm,
          runSpacing: Insets.sm,
          crossAxisAlignment: WrapCrossAlignment.center,
          children: <Widget>[
            ConstrainedBox(
              constraints: const BoxConstraints(minWidth: 120, maxWidth: 220),
              child: TextField(
                controller: _amount,
                keyboardType: TextInputType.number,
                inputFormatters: <TextInputFormatter>[
                  FilteringTextInputFormatter.digitsOnly,
                  LengthLimitingTextInputFormatter(4),
                ],
                decoration: InputDecoration(
                  labelText: widget.label ?? l10n.ttWaitAmountLabel,
                  errorText: invalid ? l10n.ttWaitInvalid : null,
                  errorMaxLines: 3,
                ),
                onChanged: (_) => _changed(),
              ),
            ),
            SegmentedButton<bool>(
              segments: <ButtonSegment<bool>>[
                ButtonSegment<bool>(
                  value: false,
                  label: Text(l10n.ttWaitUnitHours),
                ),
                ButtonSegment<bool>(
                  value: true,
                  label: Text(l10n.ttWaitUnitDays),
                ),
              ],
              selected: <bool>{_days},
              onSelectionChanged: (Set<bool> v) {
                _days = v.first;
                _changed();
              },
            ),
          ],
        ),
      ],
    );
  }
}

/// Asks before a wait shorter than the rule's.
Future<bool> confirmShorterWait(
  BuildContext context, {
  required int chosenHours,
  required int ruleHours,
}) {
  final AppLocalizations l10n = context.l10n;
  return showConfirmDialog(
    context,
    title: l10n.ttShorterWaitTitle,
    body: l10n.ttShorterWaitBody(
      waitText(l10n, chosenHours),
      waitText(l10n, ruleHours),
    ),
    confirmLabel: l10n.ttShorterWaitConfirm,
  );
}

/// A bottom sheet to pick a new wait counted from now. Returns the hours,
/// or null when dismissed.
Future<int?> showWaitSheet(
  BuildContext context, {
  required String title,
  int? initialHours,
}) => showModalBottomSheet<int>(
  context: context,
  isScrollControlled: true,
  useSafeArea: true,
  showDragHandle: true,
  builder: (BuildContext context) =>
      _WaitSheet(title: title, initialHours: initialHours),
);

class _WaitSheet extends StatefulWidget {
  const _WaitSheet({required this.title, this.initialHours});

  final String title;
  final int? initialHours;

  @override
  State<_WaitSheet> createState() => _WaitSheetState();
}

class _WaitSheetState extends State<_WaitSheet> {
  int? _hours;

  @override
  void initState() {
    super.initState();
    _hours = widget.initialHours;
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final int? hours = _hours;
    return Padding(
      padding: EdgeInsets.only(
        left: Insets.md,
        right: Insets.md,
        bottom: MediaQuery.viewInsetsOf(context).bottom + Insets.md,
      ),
      child: SingleChildScrollView(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: <Widget>[
            Semantics(
              header: true,
              child: Text(
                widget.title,
                style: Theme.of(context).textTheme.titleLarge,
              ),
            ),
            const SizedBox(height: Insets.xs),
            Text(l10n.ttChangeWaitHelp),
            const SizedBox(height: Insets.md),
            WaitChooser(
              initialHours: widget.initialHours,
              onChanged: (int? h) => setState(() => _hours = h),
            ),
            const SizedBox(height: Insets.md),
            FilledButton(
              onPressed: hours == null
                  ? null
                  : () => Navigator.of(context).pop(hours),
              child: Text(l10n.ttWaitApply),
            ),
          ],
        ),
      ),
    );
  }
}
