import 'package:flutter/material.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/splitwise_import/domain/splitwise_import_display.dart';

/// "Import from Splitwise" on a group's screen: admins of an active group
/// start or continue an import there; everyone else sees the history
/// read-only.
class SplitwiseImportEntry extends StatelessWidget {
  /// Creates the entry for [group].
  const SplitwiseImportEntry({required this.group, super.key});

  /// The group.
  final GroupDetail group;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return Card(
      child: ListTile(
        leading: const CircleAvatar(
          child: Icon(Icons.move_down_outlined, size: 20),
        ),
        title: Text(l10n.swiTitle),
        subtitle: Text(
          canImportSplitwise(group) ? l10n.swiEntryAdmin : l10n.swiEntryMember,
        ),
        trailing: const Icon(Icons.chevron_right),
        onTap: () => context.push(AppRoutes.groupSplitwiseImport(group.id)),
      ),
    );
  }
}
