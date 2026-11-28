import 'package:flutter/material.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/widgets/brand_mark.dart';
import 'package:montra_mobile/core/widgets/hero_surface.dart';
import 'package:montra_mobile/core/widgets/layout.dart';

/// First screen for signed-out users. States only what is true today: the
/// product is free, private by default and works without linking a bank.
class WelcomeScreen extends StatelessWidget {
  /// Creates the screen.
  const WelcomeScreen({this.next, super.key});

  /// Where to go after signing in (a safe in-app path), kept on the way to
  /// sign-in or sign-up.
  final String? next;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return Scaffold(
      body: SafeArea(
        child: SingleChildScrollView(
          child: ContentFrame(
            padding: const EdgeInsets.all(Insets.lg),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: <Widget>[
                const SizedBox(height: Insets.md),
                HeroSurface(
                  padding: const EdgeInsets.all(Insets.lg),
                  child: Builder(
                    builder: (BuildContext context) {
                      final ThemeData hero = Theme.of(context);
                      final BrandColors brand = BrandColors.of(context);
                      return Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: <Widget>[
                          BrandMark(
                            size: 56,
                            background: brand.highlight,
                            foreground: brand.onHighlight,
                          ),
                          const SizedBox(height: Insets.lg),
                          Semantics(
                            header: true,
                            child: Text(
                              l10n.appTitle,
                              style: hero.textTheme.displaySmall,
                            ),
                          ),
                          const SizedBox(height: Insets.sm),
                          Text(
                            l10n.welcomeTagline,
                            style: hero.textTheme.titleMedium?.copyWith(
                              color: hero.colorScheme.onSurfaceVariant,
                              fontWeight: FontWeight.w500,
                            ),
                          ),
                        ],
                      );
                    },
                  ),
                ),
                const SizedBox(height: Insets.xl),
                _Principle(
                  icon: Icons.volunteer_activism_outlined,
                  title: l10n.welcomeFreeTitle,
                  body: l10n.welcomeFreeBody,
                ),
                _Principle(
                  icon: Icons.lock_outline,
                  title: l10n.welcomePrivateTitle,
                  body: l10n.welcomePrivateBody,
                ),
                _Principle(
                  icon: Icons.edit_note_outlined,
                  title: l10n.welcomeManualTitle,
                  body: l10n.welcomeManualBody,
                ),
                const SizedBox(height: Insets.xl),
                FilledButton(
                  style: FilledButton.styleFrom(
                    minimumSize: const Size.fromHeight(48),
                  ),
                  onPressed: () =>
                      context.push(AppRoutes.withNext(AppRoutes.signUp, next)),
                  child: Text(l10n.welcomeCreateAccount),
                ),
                const SizedBox(height: Insets.sm + Insets.xs),
                OutlinedButton(
                  style: OutlinedButton.styleFrom(
                    minimumSize: const Size.fromHeight(48),
                  ),
                  onPressed: () =>
                      context.push(AppRoutes.withNext(AppRoutes.signIn, next)),
                  child: Text(l10n.welcomeSignIn),
                ),
                const SizedBox(height: Insets.sm),
                TextButton(
                  onPressed: () => context.push(AppRoutes.contact),
                  child: Text(l10n.contactEntry),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _Principle extends StatelessWidget {
  const _Principle({
    required this.icon,
    required this.title,
    required this.body,
  });

  final IconData icon;
  final String title;
  final String body;

  @override
  Widget build(BuildContext context) {
    final ThemeData theme = Theme.of(context);
    return MergeSemantics(
      child: Padding(
        padding: const EdgeInsets.only(bottom: Insets.md + Insets.xs),
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            ExcludeSemantics(
              child: DecoratedBox(
                decoration: BoxDecoration(
                  color: theme.colorScheme.primaryContainer,
                  borderRadius: BorderRadius.circular(14),
                ),
                child: Padding(
                  padding: const EdgeInsets.all(10),
                  child: Icon(
                    icon,
                    size: 22,
                    color: theme.colorScheme.onPrimaryContainer,
                  ),
                ),
              ),
            ),
            const SizedBox(width: Insets.md),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Text(title, style: theme.textTheme.titleSmall),
                  const SizedBox(height: Insets.xs),
                  Text(body, style: theme.textTheme.bodyMedium),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }
}
