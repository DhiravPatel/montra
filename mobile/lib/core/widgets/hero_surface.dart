import 'package:flutter/material.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';

/// The deep brand surface behind a screen's headline figure (net worth on
/// Home, the total saved on Goals...). Use at most one per screen.
///
/// Widgets inside read the ordinary theme: text, icons, dividers and
/// `onSurfaceVariant` are re-pointed to the hero palette ([BrandColors]),
/// so `MoneyText`, `Text` and `Icon` need no special styling. With high
/// contrast it is a plain black panel with a solid border.
class HeroSurface extends StatelessWidget {
  /// Creates the surface.
  const HeroSurface({
    required this.child,
    this.padding = const EdgeInsets.all(20),
    super.key,
  });

  /// Content.
  final Widget child;

  /// Padding around [child].
  final EdgeInsetsGeometry padding;

  @override
  Widget build(BuildContext context) {
    final ThemeData theme = Theme.of(context);
    final BrandColors brand = BrandColors.of(context);
    final bool flat = brand.hero == brand.heroEnd;
    final ColorScheme scheme = theme.colorScheme.copyWith(
      surface: brand.hero,
      onSurface: brand.onHero,
      onSurfaceVariant: brand.onHeroMuted,
      primary: brand.highlight,
      onPrimary: brand.onHighlight,
      outline: brand.onHeroMuted,
      outlineVariant: brand.onHero.withValues(alpha: 0.16),
      surfaceContainerHighest: brand.onHero.withValues(alpha: 0.14),
    );
    final Color tint = brand.onHero.withValues(alpha: 0.14);
    final BorderRadius radius = BorderRadius.circular(24);
    return DecoratedBox(
      decoration: BoxDecoration(
        borderRadius: radius,
        border: Border.all(color: brand.heroBorder, width: flat ? 2 : 1),
        gradient: flat
            ? null
            : LinearGradient(
                begin: Alignment.topLeft,
                end: Alignment.bottomRight,
                colors: <Color>[brand.hero, brand.heroEnd],
              ),
        color: flat ? brand.hero : null,
        boxShadow: flat
            ? null
            : <BoxShadow>[
                BoxShadow(
                  color: brand.hero.withValues(alpha: 0.28),
                  blurRadius: 24,
                  offset: const Offset(0, 12),
                  spreadRadius: -8,
                ),
              ],
      ),
      child: ClipRRect(
        borderRadius: radius,
        child: DecoratedBox(
          // A soft highlight in the top corner (decorative).
          decoration: BoxDecoration(
            gradient: flat
                ? null
                : RadialGradient(
                    center: Alignment.topRight,
                    radius: 1.1,
                    colors: <Color>[
                      brand.highlight.withValues(alpha: 0.18),
                      brand.highlight.withValues(alpha: 0),
                    ],
                  ),
          ),
          child: Theme(
            data: theme.copyWith(
              colorScheme: scheme,
              textTheme: theme.textTheme.apply(
                bodyColor: brand.onHero,
                displayColor: brand.onHero,
              ),
              iconTheme: theme.iconTheme.copyWith(color: brand.onHero),
              dividerTheme: theme.dividerTheme.copyWith(
                color: scheme.outlineVariant,
              ),
              // List rows and chips carry their own text colours in the
              // app theme; on the hero they follow its palette.
              listTileTheme: theme.listTileTheme.copyWith(
                iconColor: brand.onHeroMuted,
                textColor: brand.onHero,
                titleTextStyle: theme.listTileTheme.titleTextStyle?.copyWith(
                  color: brand.onHero,
                ),
                subtitleTextStyle: theme.listTileTheme.subtitleTextStyle
                    ?.copyWith(color: brand.onHeroMuted),
              ),
              progressIndicatorTheme: theme.progressIndicatorTheme.copyWith(
                color: brand.highlight,
                linearTrackColor: tint,
              ),
              chipTheme: theme.chipTheme.copyWith(
                backgroundColor: tint,
                selectedColor: tint,
                side: BorderSide(color: scheme.outlineVariant),
                labelStyle: theme.chipTheme.labelStyle?.copyWith(
                  color: brand.onHero,
                ),
              ),
              extensions: <ThemeExtension<dynamic>>[
                brand,
                // Status pills become translucent panels with the hero's
                // own text colour, so they keep their contrast.
                StatusColors.of(context).copyWith(
                  success: brand.highlight,
                  successContainer: tint,
                  onSuccessContainer: brand.onHero,
                  warning: const Color(0xFFFFD88A),
                  warningContainer: tint,
                  onWarningContainer: brand.onHero,
                ),
              ],
            ),
            child: DefaultTextStyle.merge(
              style: TextStyle(color: brand.onHero),
              child: IconTheme.merge(
                data: IconThemeData(color: brand.onHero),
                child: Padding(padding: padding, child: child),
              ),
            ),
          ),
        ),
      ),
    );
  }
}
