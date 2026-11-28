import 'package:flutter/material.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/features/splitwise_import/domain/splitwise_import_codes.dart';

/// What a Splitwise import screen could not load.
enum SplitwiseMissing {
  /// The group (it is gone, or the user is not a member: the API answers
  /// 404 to non-members).
  group,

  /// One import (gone, or in another group).
  batch,
}

/// A Splitwise import screen's load error: a not-found state for a group
/// the user can't see or an import that is gone, the shared error state
/// (offline, permission, generic) otherwise.
class SplitwiseLoadError extends StatelessWidget {
  /// Creates the view for [error].
  const SplitwiseLoadError({
    required this.error,
    required this.onRetry,
    required this.groupId,
    this.missing = SplitwiseMissing.group,
    super.key,
  });

  /// The failure.
  final Object error;

  /// Loads again.
  final VoidCallback onRetry;

  /// The group of the screen.
  final String groupId;

  /// What a 404 is about.
  final SplitwiseMissing missing;

  @override
  Widget build(BuildContext context) {
    final Object e = error;
    if (e is! ApiException || e.code != ErrorObjectCode.notFound) {
      return ErrorStateView(error: e, onRetry: onRetry);
    }
    final AppLocalizations l10n = context.l10n;
    final bool group = missing == SplitwiseMissing.group;
    return MessageStateView(
      icon: Icons.search_off_outlined,
      title: group ? l10n.swiGroupNotFoundTitle : l10n.swiImportNotFoundTitle,
      body: group ? l10n.swiGroupNotFoundBody : l10n.swiImportNotFoundBody,
      action: OutlinedButton.icon(
        onPressed: () => GoRouter.of(context).go(
          group ? AppRoutes.groups : AppRoutes.groupSplitwiseImport(groupId),
        ),
        icon: const Icon(Icons.arrow_back),
        label: Text(group ? l10n.swiBackToGroups : l10n.swiHistory),
      ),
    );
  }
}

/// A refused import action in words. The field answers to a change
/// (`VALIDATION_ERROR` with `splitwise_member_twice`,
/// `splitwise_member_not_active`, `splitwise_name_unknown`,
/// `splitwise_rate_currency` or `splitwise_rate_invalid`) name the member
/// or currency; everything else is described as everywhere else.
String describeSplitwiseError(AppLocalizations l10n, Object error) {
  if (error is ApiException && error.code == ErrorObjectCode.validationError) {
    for (final Detail detail in error.details) {
      final String? text = splitwiseDetailMessage(l10n, detail);
      if (text != null) {
        return text;
      }
    }
  }
  return describeError(l10n, error);
}
