import 'package:flutter/widgets.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/router/route_page.dart';
import 'package:montra_mobile/features/price_book/presentation/add_from_transaction_screen.dart';
import 'package:montra_mobile/features/price_book/presentation/inflation_screen.dart';
import 'package:montra_mobile/features/price_book/presentation/price_book_screen.dart';
import 'package:montra_mobile/features/price_book/presentation/price_book_settings_screen.dart';
import 'package:montra_mobile/features/price_book/presentation/product_detail_screen.dart';
import 'package:montra_mobile/features/price_book/presentation/product_form_screen.dart';
import 'package:montra_mobile/features/price_book/presentation/receipt_price_suggestions.dart';
import 'package:montra_mobile/features/price_book/presentation/vehicle_fuel_screen.dart';

/// A server ID (UUID); anything else in a link is ignored.
final RegExp _opaqueId = RegExp(
  r'^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$',
);

String? _idParam(Map<String, String> q, String name) {
  final String? v = q[name];
  return v != null && _opaqueId.hasMatch(v) ? v : null;
}

/// Top-level routes (pushed over the tabs) for: My Price Book.
///
/// `/price-book/new` takes `receipt_id` and `line_item_id` ("Track this
/// product" from a receipt line: IDs only, both UUIDs, or the form opens
/// by hand); `/price-book/add` takes `transaction_id` ("Add to Price
/// Book"); `/price-book/products/:id` takes `fill=1` (open the fill-up
/// form of fuel linked to a vehicle).
List<RouteBase> priceBookRoutes() => <RouteBase>[
  GoRoute(
    path: AppRoutes.priceBook,
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, const PriceBookScreen()),
  ),
  GoRoute(
    path: AppRoutes.priceBookNew,
    pageBuilder: (BuildContext context, GoRouterState state) {
      final Map<String, String> q = state.uri.queryParameters;
      final String? receiptId = _idParam(q, 'receipt_id');
      final String? lineItemId = _idParam(q, 'line_item_id');
      final bool fromLine = receiptId != null && lineItemId != null;
      return routePage(
        state,
        ProductFormScreen(
          receiptId: fromLine ? receiptId : null,
          lineItemId: fromLine ? lineItemId : null,
        ),
      );
    },
  ),
  GoRoute(
    path: '/price-book/add',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      AddFromTransactionScreen(
        transactionId: state.uri.queryParameters['transaction_id'] ?? '',
      ),
    ),
  ),
  GoRoute(
    path: AppRoutes.priceBookInflation,
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, const InflationScreen()),
  ),
  GoRoute(
    path: AppRoutes.priceBookSettings,
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, const PriceBookSettingsScreen()),
  ),
  GoRoute(
    path: '/price-book/products/:id',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      ProductDetailScreen(
        productId: state.pathParameters['id']!,
        openFill: state.uri.queryParameters['fill'] == '1',
      ),
    ),
  ),
  GoRoute(
    path: '/price-book/products/:id/edit',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      ProductFormScreen(productId: state.pathParameters['id']),
    ),
  ),
  GoRoute(
    path: '/price-book/vehicles/:id',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      VehicleFuelScreen(vehicleItemId: state.pathParameters['id']!),
    ),
  ),
  GoRoute(
    path: '/price-book/receipts/:id',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      ReceiptPriceSuggestionsScreen(receiptId: state.pathParameters['id']!),
    ),
  ),
];
