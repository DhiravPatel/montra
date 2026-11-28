import 'package:montra_mobile/app/router/app_routes.dart';

/// Kitty locations beyond those in [AppRoutes] (owned by the feature).
abstract final class KittyPaths {
  /// The kitty's settings (edit form).
  static String settings(String groupId, String kittyId) =>
      '${AppRoutes.groupKitty(groupId, kittyId)}/settings';

  /// "I've paid" ([record] false) or, for the holder, record a contribution
  /// received from a member.
  static String contribute(
    String groupId,
    String kittyId, {
    bool record = false,
  }) => Uri(
    path: '${AppRoutes.groupKitty(groupId, kittyId)}/contribute',
    queryParameters: record ? <String, String>{'record': '1'} : null,
  ).toString();

  /// Count the kitty's cash.
  static String count(String groupId, String kittyId) =>
      '${AppRoutes.groupKitty(groupId, kittyId)}/count';

  /// Request a top-up.
  static String topUp(String groupId, String kittyId) =>
      '${AppRoutes.groupKitty(groupId, kittyId)}/top-up';

  /// The close plan (and settle-up once closing started).
  static String close(String groupId, String kittyId) =>
      '${AppRoutes.groupKitty(groupId, kittyId)}/close';

  /// Add an expense paid from kitty [kittyId] of group [groupId].
  static String addExpense(String groupId, String kittyId) => Uri(
    path: AppRoutes.newGroupExpense(groupId),
    queryParameters: <String, String>{'kitty': kittyId},
  ).toString();
}
