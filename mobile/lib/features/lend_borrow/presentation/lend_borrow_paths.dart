import 'package:montra_mobile/app/router/app_routes.dart';

/// Lend & Borrow locations beyond those in [AppRoutes] (owned by the
/// feature).
abstract final class LendBorrowPaths {
  /// Record a repayment on IOU [id].
  static String repay(String id) => '${AppRoutes.lendBorrowIou(id)}/repay';

  /// Propose (or suggest) a change to IOU [id].
  static String propose(String id) => '${AppRoutes.lendBorrowIou(id)}/propose';

  /// Forgive all or part of IOU [id].
  static String forgive(String id) => '${AppRoutes.lendBorrowIou(id)}/forgive';

  /// Mark item loan [id] returned.
  static String returnItem(String id) =>
      '${AppRoutes.lendBorrowItem(id)}/return';

  /// Propose a change to confirmed shared item loan [id].
  static String proposeItem(String id) =>
      '${AppRoutes.lendBorrowItem(id)}/propose';

  /// Record item loan [id] as lost or damaged.
  static String closeItem(String id) => '${AppRoutes.lendBorrowItem(id)}/close';
}
