import 'package:flutter/widgets.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/router/route_page.dart';
import 'package:montra_mobile/features/gift_register/presentation/envelope_finish_screen.dart';
import 'package:montra_mobile/features/gift_register/presentation/envelope_screen.dart';
import 'package:montra_mobile/features/gift_register/presentation/event_form_screen.dart';
import 'package:montra_mobile/features/gift_register/presentation/event_screen.dart';
import 'package:montra_mobile/features/gift_register/presentation/families_screens.dart';
import 'package:montra_mobile/features/gift_register/presentation/gift_form_screen.dart';
import 'package:montra_mobile/features/gift_register/presentation/gift_settings_screen.dart';
import 'package:montra_mobile/features/gift_register/presentation/gifts_home_screen.dart';
import 'package:montra_mobile/features/gift_register/presentation/invitations_screen.dart';
import 'package:montra_mobile/features/gift_register/presentation/seasons_screen.dart';

/// Top-level routes (pushed over the tabs) for: the Gift Register.
///
/// Event and season paths are the notification deep links
/// (`/gifts/events/{id}`, `/gifts/seasons/{id}`); `/gifts?register={id}`
/// opens a register the user co-edits; `/gifts/invitations` is the
/// invitee's inbox and `/gifts/settings` the owner's co-editor settings.
List<RouteBase> giftRegisterRoutes() => <RouteBase>[
  GoRoute(
    path: AppRoutes.gifts,
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      GiftsHomeScreen(registerId: state.uri.queryParameters['register']),
    ),
  ),
  GoRoute(
    path: '/gifts/new',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      GiftFormScreen(
        direction: state.uri.queryParameters['direction'],
        eventId: state.uri.queryParameters['event'],
        familyId: state.uri.queryParameters['family'],
      ),
    ),
  ),
  GoRoute(
    path: '/gifts/entries/:id/edit',
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, GiftFormScreen(giftId: state.pathParameters['id'])),
  ),
  GoRoute(
    path: AppRoutes.giftInvitations,
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, const GiftInvitationsScreen()),
  ),
  GoRoute(
    path: AppRoutes.giftFamilies,
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      GiftFamiliesScreen(initialQuery: state.uri.queryParameters['q']),
    ),
  ),
  GoRoute(
    path: '/gifts/families/:id',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      GiftFamilyScreen(familyId: state.pathParameters['id']!),
    ),
  ),
  GoRoute(
    path: AppRoutes.giftEvents,
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, const GiftEventsScreen()),
  ),
  GoRoute(
    path: '/gifts/events/new',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      GiftEventFormScreen(
        side: state.uri.queryParameters['side'],
        familyId: state.uri.queryParameters['family'],
      ),
    ),
  ),
  GoRoute(
    path: '/gifts/events/:id',
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, GiftEventScreen(eventId: state.pathParameters['id']!)),
  ),
  GoRoute(
    path: '/gifts/events/:id/edit',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      GiftEventFormScreen(eventId: state.pathParameters['id']),
    ),
  ),
  GoRoute(
    path: '/gifts/events/:id/envelopes',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      GiftEnvelopeScreen(eventId: state.pathParameters['id']!),
    ),
  ),
  GoRoute(
    path: '/gifts/events/:id/envelopes/finish',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      GiftEnvelopeFinishScreen(eventId: state.pathParameters['id']!),
    ),
  ),
  GoRoute(
    path: AppRoutes.giftSeasons,
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, const GiftSeasonsScreen()),
  ),
  GoRoute(
    path: '/gifts/seasons/:id',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      GiftSeasonScreen(seasonId: state.pathParameters['id']!),
    ),
  ),
  GoRoute(
    path: AppRoutes.giftSettings,
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, const GiftSettingsScreen()),
  ),
];
