import 'package:flutter/material.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/features/claims/presentation/claims_widgets.dart';

/// The Home widget `claims` (`GET /claims/summary`): what employers owe
/// per currency, open claims and the oldest wait.
class ClaimsDashboardCard extends StatelessWidget {
  /// Creates the card; [title] is the widget's name.
  const ClaimsDashboardCard({required this.title, super.key});

  /// The widget's name.
  final String title;

  @override
  Widget build(BuildContext context) => OwedByEmployersCard(
    title: title,
    trailing: TextButton(
      onPressed: () => context.push(AppRoutes.claims),
      child: Text(context.l10n.actionSeeAll),
    ),
  );
}
