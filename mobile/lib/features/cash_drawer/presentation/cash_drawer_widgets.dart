import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/features/cash_drawer/domain/cash_drawer_display.dart';

/// The not-found, not-a-cash-account and failure states of a drawer
/// screen (an account the user does not own answers "not found").
class CashDrawerErrorState extends StatelessWidget {
  /// Creates the state for [error].
  const CashDrawerErrorState({
    required this.error,
    required this.accountId,
    required this.onRetry,
    super.key,
  });

  /// The failure.
  final Object error;

  /// The account in the location.
  final String accountId;

  /// Loads the drawer again.
  final VoidCallback onRetry;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    if (isDrawerNotFound(error)) {
      return MessageStateView(
        icon: Icons.account_balance_wallet_outlined,
        title: l10n.cashDrawerNotFound,
        body: l10n.cashDrawerNotFoundBody,
        action: FilledButton(
          onPressed: () => context.go(AppRoutes.accounts),
          child: Text(l10n.cashDrawerToAccounts),
        ),
      );
    }
    if (isNotCashAccount(error)) {
      return MessageStateView(
        icon: Icons.payments_outlined,
        title: l10n.cashDrawerNotCash,
        body: l10n.cashDrawerNotCashBody,
        action: FilledButton(
          onPressed: () => context.go(AppRoutes.accountDetail(accountId)),
          child: Text(l10n.cashDrawerToAccount),
        ),
      );
    }
    return ErrorStateView(error: error, onRetry: onRetry);
  }
}

/// The "archived or closed" notice of an inactive drawer.
class InactiveDrawerNotice extends StatelessWidget {
  /// Creates the notice.
  const InactiveDrawerNotice({super.key});

  @override
  Widget build(BuildContext context) => NoticeBanner(
    tone: NoticeTone.warning,
    title: context.l10n.cashDrawerInactive,
    message: context.l10n.cashDrawerInactiveBody,
  );
}

/// A small colour swatch of an envelope (decorative: the name is the
/// meaning).
class EnvelopeSwatch extends StatelessWidget {
  /// Creates the swatch for [color] (`#RRGGBB`).
  const EnvelopeSwatch(this.color, {this.size = 16, super.key});

  /// The colour.
  final String color;

  /// Diameter.
  final double size;

  @override
  Widget build(BuildContext context) => ExcludeSemantics(
    child: Container(
      width: size,
      height: size,
      decoration: BoxDecoration(
        color: envelopeColor(color),
        shape: BoxShape.circle,
        border: Border.all(color: Theme.of(context).colorScheme.outline),
      ),
    ),
  );
}

/// A section card with its own loading and error state.
class SectionState<T> extends StatelessWidget {
  /// Creates the section for [value].
  const SectionState({
    required this.title,
    required this.value,
    required this.onRetry,
    required this.builder,
    this.errorTitle,
    this.description,
    this.trailing,
    super.key,
  });

  /// Heading.
  final String title;

  /// Short explanation under the heading.
  final String? description;

  /// Widget next to the heading.
  final Widget? trailing;

  /// What is loading.
  final AsyncValue<T> value;

  /// Retries after a failure.
  final VoidCallback onRetry;

  /// Heading of the failure state.
  final String? errorTitle;

  /// The content once loaded.
  final List<Widget> Function(T data) builder;

  @override
  Widget build(BuildContext context) {
    final AsyncValue<T> v = value;
    final List<Widget> body;
    if (v.hasError && !v.isLoading) {
      body = <Widget>[
        Padding(
          padding: const EdgeInsets.all(Insets.md),
          child: NoticeBanner(
            tone: NoticeTone.error,
            title: errorTitle,
            message: describeSectionError(context, v.error!),
            action: OutlinedButton(
              onPressed: onRetry,
              child: Text(context.l10n.actionRetry),
            ),
          ),
        ),
      ];
    } else if (v.hasValue) {
      body = builder(v.requireValue);
    } else {
      body = const <Widget>[CompactLoading()];
    }
    return SectionCard(
      title: title,
      trailing: trailing,
      children: <Widget>[
        if (description != null)
          Padding(
            padding: const EdgeInsets.fromLTRB(
              Insets.md,
              0,
              Insets.md,
              Insets.sm,
            ),
            child: Text(
              description!,
              style: Theme.of(context).textTheme.bodySmall,
            ),
          ),
        ...body,
      ],
    );
  }
}

/// The message of a section failure.
String describeSectionError(BuildContext context, Object error) =>
    cashDrawerErrorMessage(
      context.l10n,
      error,
      locale: Localizations.localeOf(context).toString(),
    );

/// Opens a scrollable bottom sheet that makes room for the keyboard.
Future<T?> showCashSheet<T>(
  BuildContext context, {
  required WidgetBuilder builder,
}) => showModalBottomSheet<T>(
  context: context,
  useSafeArea: true,
  showDragHandle: true,
  isScrollControlled: true,
  builder: (BuildContext sheetContext) => Padding(
    padding: EdgeInsets.only(
      bottom: MediaQuery.viewInsetsOf(sheetContext).bottom,
    ),
    child: builder(sheetContext),
  ),
);

/// The frame of a form sheet: heading, explanation, a general error and
/// the fields.
class SheetForm extends StatelessWidget {
  /// Creates the frame.
  const SheetForm({
    required this.title,
    required this.children,
    this.description,
    this.error,
    super.key,
  });

  /// Heading.
  final String title;

  /// Explanation under the heading.
  final String? description;

  /// A failure that is not about one field.
  final String? error;

  /// Fields and buttons.
  final List<Widget> children;

  @override
  Widget build(BuildContext context) {
    final ThemeData theme = Theme.of(context);
    return SingleChildScrollView(
      padding: const EdgeInsets.fromLTRB(Insets.md, 0, Insets.md, Insets.lg),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          Semantics(
            header: true,
            child: Text(title, style: theme.textTheme.titleLarge),
          ),
          if (description != null) ...<Widget>[
            const SizedBox(height: Insets.xs),
            Text(description!, style: theme.textTheme.bodyMedium),
          ],
          const SizedBox(height: Insets.md),
          if (error != null) ...<Widget>[
            NoticeBanner(tone: NoticeTone.error, message: error!),
            const SizedBox(height: Insets.md),
          ],
          ...children,
        ],
      ),
    );
  }
}

/// The name of envelope [id] on [board], or Unassigned for null.
String envelopeNameOf(
  AppLocalizations l10n,
  CashEnvelopeBoardDto board,
  String? id,
) {
  if (id == null) {
    return l10n.cashDrawerEnvelopesUnassigned;
  }
  for (final CashEnvelopeDto e in board.envelopes) {
    if (e.id == id) {
      return e.name;
    }
  }
  return l10n.cashDrawerEnvelopesUnassigned;
}

/// The active envelopes of [board].
List<CashEnvelopeDto> activeEnvelopes(CashEnvelopeBoardDto board) =>
    <CashEnvelopeDto>[
      for (final CashEnvelopeDto e in board.envelopes)
        if (e.status != CashEnvelopeDtoStatus.archived) e,
    ];

/// A small in-card loading state (announced to screen readers) that grows
/// with the text instead of needing a fixed height.
class CompactLoading extends StatelessWidget {
  /// Creates the state; [label] defaults to the app's "Loading".
  const CompactLoading({this.label, super.key});

  /// What is loading.
  final String? label;

  @override
  Widget build(BuildContext context) {
    final String text = label ?? context.l10n.loadingLabel;
    return Semantics(
      liveRegion: true,
      label: text,
      child: ExcludeSemantics(
        child: Padding(
          padding: const EdgeInsets.all(Insets.md),
          child: Row(
            children: <Widget>[
              const SizedBox.square(
                dimension: 24,
                child: CircularProgressIndicator(strokeWidth: 3),
              ),
              const SizedBox(width: Insets.md),
              Expanded(child: Text(text)),
            ],
          ),
        ),
      ),
    );
  }
}
