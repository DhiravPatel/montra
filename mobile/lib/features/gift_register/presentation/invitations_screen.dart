import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/features/gift_register/application/gift_register_providers.dart';
import 'package:montra_mobile/features/gift_register/domain/gift_display.dart';
import 'package:montra_mobile/features/gift_register/presentation/gift_widgets.dart';
import 'package:montra_mobile/features/people/presentation/people_pickers.dart';

/// The user's inbox of invitations to co-edit a friend's gift register
/// (`/gifts/invitations`, the invitation notification's link). Accepting
/// opens that register; declining shares nothing. An invitation answered
/// or withdrawn meanwhile is said plainly and the list read again.
class GiftInvitationsScreen extends ConsumerWidget {
  /// Creates the screen.
  const GiftInvitationsScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    return Scaffold(
      appBar: AppBar(title: Text(l10n.giftInvitationsTitle)),
      body: GiftValueView<List<GiftInvitation>>(
        value: ref.watch(giftInvitationsProvider),
        onRetry: () => ref.invalidate(giftInvitationsProvider),
        loadingLabel: l10n.giftInvitationsLoading,
        data: (List<GiftInvitation> list) {
          final List<GiftInvitation> pending = <GiftInvitation>[
            for (final GiftInvitation i in list)
              if (i.status == GiftInvitationStatus.pending) i,
          ];
          return RefreshIndicator(
            onRefresh: () async {
              ref.invalidate(giftInvitationsProvider);
              try {
                await ref.read(giftInvitationsProvider.future);
              } on Object {
                // Shown by the list state.
              }
            },
            child: pending.isEmpty
                ? ListView(
                    physics: const AlwaysScrollableScrollPhysics(),
                    children: <Widget>[
                      const SizedBox(height: Insets.lg),
                      MessageStateView(
                        icon: Icons.mark_email_read_outlined,
                        title: l10n.giftInvitationsEmpty,
                        body: l10n.giftInvitationsEmptyBody,
                      ),
                    ],
                  )
                : ListView(
                    physics: const AlwaysScrollableScrollPhysics(),
                    padding: const EdgeInsets.all(Insets.md),
                    children: <Widget>[
                      for (final GiftInvitation i in pending)
                        _InvitationCard(invitation: i),
                      Text(
                        l10n.giftPrivacyNote,
                        style: Theme.of(context).textTheme.bodySmall,
                      ),
                    ],
                  ),
          );
        },
      ),
    );
  }
}

class _InvitationCard extends ConsumerStatefulWidget {
  const _InvitationCard({required this.invitation});

  final GiftInvitation invitation;

  @override
  ConsumerState<_InvitationCard> createState() => _InvitationCardState();
}

class _InvitationCardState extends ConsumerState<_InvitationCard> {
  bool _busy = false;

  String _name(AppLocalizations l10n) =>
      widget.invitation.owner.displayName ?? l10n.giftSomeoneElse;

  /// A failed answer: an invitation answered, withdrawn or gone meanwhile
  /// is said and the inbox read again.
  void _failed(Object error) {
    if (!mounted) {
      return;
    }
    final AppLocalizations l10n = context.l10n;
    setState(() => _busy = false);
    if (giftNotFound(error) || giftHasCode(error, 'invitation_not_pending')) {
      ref.invalidate(giftInvitationsProvider);
      showSnack(
        context,
        giftNotFound(error)
            ? l10n.giftInvitationGone
            : l10n.giftErrInvitationAnswered,
      );
      return;
    }
    showSnack(
      context,
      giftHasCode(error, 'co_editor_must_be_friend')
          ? l10n.giftInvitationNotFriends
          : giftError(l10n, error),
    );
  }

  Future<void> _accept() async {
    final AppLocalizations l10n = context.l10n;
    // The inbox is read again once accepted, so this card may be gone by
    // the time the answer arrives.
    final GoRouter router = GoRouter.of(context);
    final ScaffoldMessengerState? messenger = ScaffoldMessenger.maybeOf(
      context,
    );
    final String name = _name(l10n);
    setState(() => _busy = true);
    try {
      final GiftRegister r = await ref
          .read(giftActionsProvider)
          .acceptInvitation(widget.invitation.id);
      messenger
        ?..hideCurrentSnackBar()
        ..showSnackBar(
          SnackBar(content: Text(l10n.giftInvitationAccepted(name))),
        );
      // The register they now co-edit.
      unawaited(router.pushReplacement<void>(AppRoutes.giftsRegister(r.id)));
    } on Object catch (error) {
      _failed(error);
    }
  }

  Future<void> _decline() async {
    final AppLocalizations l10n = context.l10n;
    final bool ok = await showConfirmDialog(
      context,
      title: l10n.giftInvitationDeclineTitle,
      body: l10n.giftInvitationDeclineBody,
      confirmLabel: l10n.giftInvitationDecline,
      destructive: true,
    );
    if (!ok || !mounted) {
      return;
    }
    setState(() => _busy = true);
    try {
      await ref
          .read(giftActionsProvider)
          .declineInvitation(widget.invitation.id);
      if (mounted) {
        showSnack(context, l10n.giftInvitationDeclined);
      }
    } on Object catch (error) {
      _failed(error);
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String name = _name(l10n);
    return Card(
      margin: const EdgeInsets.only(bottom: Insets.md),
      child: Padding(
        padding: const EdgeInsets.all(Insets.md),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: <Widget>[
            MergeSemantics(
              child: Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  ExcludeSemantics(child: InitialsAvatar(name: name)),
                  const SizedBox(width: Insets.md),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: <Widget>[
                        Text(
                          l10n.giftInvitationFrom(name),
                          style: theme.textTheme.titleSmall,
                        ),
                        const SizedBox(height: Insets.xs),
                        Text(
                          l10n.giftInvitedOn(
                            LocalDates.displayDay(
                              widget.invitation.invitedAt.toLocal(),
                              locale: giftLocale(context),
                            ),
                          ),
                          style: theme.textTheme.bodySmall,
                        ),
                      ],
                    ),
                  ),
                ],
              ),
            ),
            const SizedBox(height: Insets.sm),
            Text(l10n.giftInvitationHelp, style: theme.textTheme.bodyMedium),
            const SizedBox(height: Insets.sm),
            Wrap(
              alignment: WrapAlignment.end,
              spacing: Insets.sm,
              runSpacing: Insets.sm,
              children: <Widget>[
                OutlinedButton(
                  onPressed: _busy ? null : _decline,
                  child: Text(
                    l10n.giftInvitationDecline,
                    semanticsLabel: l10n.giftInvitationDeclineFor(name),
                  ),
                ),
                FilledButton(
                  onPressed: _busy ? null : _accept,
                  child: Text(
                    l10n.giftInvitationAccept,
                    semanticsLabel: l10n.giftInvitationAcceptFor(name),
                  ),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}
