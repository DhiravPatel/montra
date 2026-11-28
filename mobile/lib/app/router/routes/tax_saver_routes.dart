import 'package:flutter/widgets.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/router/route_page.dart';
import 'package:montra_mobile/features/tax_saver/presentation/tax_category_screen.dart';
import 'package:montra_mobile/features/tax_saver/presentation/tax_documents_screen.dart';
import 'package:montra_mobile/features/tax_saver/presentation/tax_entry_detail_screen.dart';
import 'package:montra_mobile/features/tax_saver/presentation/tax_entry_form_screen.dart';
import 'package:montra_mobile/features/tax_saver/presentation/tax_rent_receipts_screen.dart';
import 'package:montra_mobile/features/tax_saver/presentation/tax_saver_screen.dart';

/// A financial year's start year from a path segment, or null.
int? _year(GoRouterState state) {
  final int? y = int.tryParse(state.pathParameters['year'] ?? '');
  return y != null && y >= 2000 && y <= 2999 ? y : null;
}

/// Top-level routes (pushed over the tabs) for: Tax Saver Tracker.
///
/// `/tax-saver` is the notification deep link (category `tax_saver`, the
/// December and January proofs reminder). An unreadable year opens the
/// overview on the current year.
List<RouteBase> taxSaverRoutes() => <RouteBase>[
  GoRoute(
    path: AppRoutes.taxSaver,
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      TaxSaverScreen(
        initialYear: int.tryParse(state.uri.queryParameters['year'] ?? ''),
      ),
    ),
  ),
  GoRoute(
    path: '/tax-saver/years/:year/categories/:category',
    pageBuilder: (BuildContext context, GoRouterState state) {
      final int? year = _year(state);
      return routePage(
        state,
        year == null
            ? const TaxSaverScreen()
            : TaxCategoryScreen(
                year: year,
                category: state.pathParameters['category']!,
              ),
      );
    },
  ),
  GoRoute(
    path: '/tax-saver/years/:year/entries/new',
    pageBuilder: (BuildContext context, GoRouterState state) {
      final int? year = _year(state);
      return routePage(
        state,
        year == null
            ? const TaxSaverScreen()
            : TaxEntryFormScreen(
                year: year,
                category: state.uri.queryParameters['category'],
                transactionId: state.uri.queryParameters['transaction_id'],
                transactionLabel:
                    state.uri.queryParameters['transaction_label'],
              ),
      );
    },
  ),
  GoRoute(
    path: '/tax-saver/years/:year/rent-receipts',
    pageBuilder: (BuildContext context, GoRouterState state) {
      final int? year = _year(state);
      return routePage(
        state,
        year == null
            ? const TaxSaverScreen()
            : TaxRentReceiptsScreen(year: year),
      );
    },
  ),
  GoRoute(
    path: '/tax-saver/years/:year/documents',
    pageBuilder: (BuildContext context, GoRouterState state) {
      final int? year = _year(state);
      return routePage(
        state,
        year == null ? const TaxSaverScreen() : TaxDocumentsScreen(year: year),
      );
    },
  ),
  GoRoute(
    path: '/tax-saver/entries/:id',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      TaxEntryDetailScreen(entryId: state.pathParameters['id']!),
    ),
  ),
  GoRoute(
    path: '/tax-saver/entries/:id/edit',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      TaxEntryFormScreen(entryId: state.pathParameters['id']),
    ),
  ),
];
