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
import 'package:montra_mobile/features/things_i_own/application/things_i_own_providers.dart';
import 'package:montra_mobile/features/things_i_own/data/things_i_own_api.dart';
import 'package:montra_mobile/features/things_i_own/domain/things_i_own_display.dart';

/// The gentle "Track warranty?" prompt on an expense's page: shown only
/// when the rule says so (`GET /owned-items/track-prompt`), with the reason
/// ("Why am I seeing this"), "Track this item" and "Don't ask again" (for
/// good). Loading and failures show nothing: the prompt is optional.
class TrackWarrantyPromptCard extends ConsumerStatefulWidget {
  /// Creates the card for [transactionId].
  const TrackWarrantyPromptCard({required this.transactionId, super.key});

  /// The expense.
  final String transactionId;

  @override
  ConsumerState<TrackWarrantyPromptCard> createState() =>
      _TrackWarrantyPromptCardState();
}

class _TrackWarrantyPromptCardState
    extends ConsumerState<TrackWarrantyPromptCard> {
  bool _busy = false;

  Future<void> _dismiss() async {
    final AppLocalizations l10n = context.l10n;
    final ThingsIOwnRevision revision = ref.read(
      thingsIOwnRevisionProvider.notifier,
    );
    setState(() => _busy = true);
    try {
      await ref
          .read(thingsIOwnApiProvider)
          .dismissTrackPrompt(widget.transactionId);
      revision.bump();
      if (mounted) {
        showSnack(context, l10n.tioPromptDismissed);
      }
    } on ApiException catch (error) {
      if (mounted) {
        showSnack(context, thingsIOwnError(l10n, error));
      }
    } finally {
      if (mounted) {
        setState(() => _busy = false);
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final TrackPrompt? p = ref
        .watch(trackPromptProvider(widget.transactionId))
        .value;
    if (p == null || !p.showValue) {
      return const SizedBox.shrink();
    }
    final String threshold = formatMoney(context, ref, p.threshold);
    return Padding(
      padding: const EdgeInsets.only(top: Insets.md),
      child: Card(
        child: Padding(
          padding: const EdgeInsets.all(Insets.md),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: <Widget>[
              Row(
                children: <Widget>[
                  const ExcludeSemantics(child: Icon(Icons.verified_outlined)),
                  const SizedBox(width: Insets.sm),
                  Expanded(
                    child: Semantics(
                      header: true,
                      child: Text(
                        l10n.tioPromptTitle,
                        style: Theme.of(context).textTheme.titleMedium,
                      ),
                    ),
                  ),
                ],
              ),
              const SizedBox(height: Insets.xs),
              Text(l10n.tioPromptBody),
              const SizedBox(height: Insets.xs),
              Text(
                trackPromptReasonText(l10n, p, threshold),
                style: Theme.of(context).textTheme.bodySmall,
              ),
              const SizedBox(height: Insets.sm),
              Wrap(
                spacing: Insets.sm,
                runSpacing: Insets.sm,
                children: <Widget>[
                  FilledButton.icon(
                    onPressed: _busy
                        ? null
                        : () => context.push(
                            AppRoutes.ownedItemNew(
                              transactionId: widget.transactionId,
                            ),
                          ),
                    icon: const Icon(Icons.add_task),
                    label: Text(l10n.tioTrackThisItem),
                  ),
                  TextButton(
                    onPressed: _busy ? null : _dismiss,
                    child: Text(l10n.tioPromptDontAsk),
                  ),
                ],
              ),
            ],
          ),
        ),
      ),
    );
  }
}
