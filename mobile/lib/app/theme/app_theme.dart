import 'package:flutter/cupertino.dart' show CupertinoPageTransitionsBuilder;
import 'package:flutter/material.dart';

/// Spacing scale (logical pixels).
abstract final class Insets {
  static const double xs = 4;
  static const double sm = 8;
  static const double md = 16;
  static const double lg = 24;
  static const double xl = 32;

  /// Readable width for forms and text on large screens.
  static const double maxContentWidth = 560;
}

/// Montra's Material 3 theme (design system v2, `docs/DESIGN_SYSTEM.md`).
///
/// * The palette is the web portal's: a deep green brand color on a soft
///   neutral canvas, white cards, and a dark "hero" surface for a screen's
///   headline figure ([BrandColors], `HeroSurface`). Every text/background
///   pair keeps accessible contrast in light and dark mode.
/// * Type is Plus Jakarta Sans (bundled, SIL OFL); Devanagari falls back to
///   the system font.
/// * Every interactive control keeps a 48dp minimum touch target.
/// * Text scales with the system setting (no clamping); layouts scroll.
/// * Page transitions honor "reduce motion" (the system setting or the
///   account's `reduced_motion`, applied through `MediaQuery`).
/// * [highContrast] themes (the system setting or the account's
///   `high_contrast`) use Material's highest contrast level, stronger
///   borders and darker status colors.
abstract final class AppTheme {
  /// Brand seed color.
  static const Color seed = Color(0xFF08775A);

  /// Bundled typeface (see `pubspec.yaml`).
  static const String fontFamily = 'PlusJakartaSans';

  /// Minimum interactive size.
  static const Size minTouchTarget = Size(48, 48);

  /// Light theme.
  static ThemeData light({bool highContrast = false}) =>
      _build(Brightness.light, highContrast: highContrast);

  /// Dark theme.
  static ThemeData dark({bool highContrast = false}) =>
      _build(Brightness.dark, highContrast: highContrast);

  /// The brand palette; high contrast keeps Material's generated
  /// highest-contrast scheme.
  static ColorScheme _scheme(Brightness brightness, bool highContrast) {
    final ColorScheme generated = ColorScheme.fromSeed(
      seedColor: seed,
      brightness: brightness,
      contrastLevel: highContrast ? 1 : 0,
    );
    if (highContrast) {
      return generated.copyWith(surfaceTint: Colors.transparent);
    }
    return brightness == Brightness.light
        ? generated.copyWith(
            primary: const Color(0xFF08775A),
            onPrimary: const Color(0xFFFFFFFF),
            primaryContainer: const Color(0xFFDEF5EA),
            onPrimaryContainer: const Color(0xFF063F30),
            secondary: const Color(0xFF2F6B58),
            onSecondary: const Color(0xFFFFFFFF),
            secondaryContainer: const Color(0xFFDEF5EA),
            onSecondaryContainer: const Color(0xFF0E1A16),
            tertiary: const Color(0xFF4A5C12),
            onTertiary: const Color(0xFFFFFFFF),
            tertiaryContainer: const Color(0xFFC6F16A),
            onTertiaryContainer: const Color(0xFF10240A),
            error: const Color(0xFFB3261E),
            onError: const Color(0xFFFFFFFF),
            errorContainer: const Color(0xFFFCEDEC),
            onErrorContainer: const Color(0xFF5F0F0B),
            surface: const Color(0xFFF4F6F3),
            onSurface: const Color(0xFF0E1A16),
            onSurfaceVariant: const Color(0xFF4B5A53),
            surfaceDim: const Color(0xFFDDE3DC),
            surfaceBright: const Color(0xFFFFFFFF),
            surfaceContainerLowest: const Color(0xFFFFFFFF),
            surfaceContainerLow: const Color(0xFFFFFFFF),
            surfaceContainer: const Color(0xFFEDF1EC),
            surfaceContainerHigh: const Color(0xFFE7ECE6),
            surfaceContainerHighest: const Color(0xFFE1E7E0),
            outline: const Color(0xFF7A877F),
            outlineVariant: const Color(0xFFDFE5DE),
            inverseSurface: const Color(0xFF15221D),
            onInverseSurface: const Color(0xFFE7EFEA),
            inversePrimary: const Color(0xFF4FD1A5),
            shadow: const Color(0xFF0E1A16),
            surfaceTint: Colors.transparent,
          )
        : generated.copyWith(
            primary: const Color(0xFF4FD1A5),
            onPrimary: const Color(0xFF032017),
            primaryContainer: const Color(0xFF0F2E24),
            onPrimaryContainer: const Color(0xFFBFF3DF),
            secondary: const Color(0xFF9FD9C2),
            onSecondary: const Color(0xFF032017),
            secondaryContainer: const Color(0xFF17382D),
            onSecondaryContainer: const Color(0xFFE7EFEA),
            tertiary: const Color(0xFFC6F16A),
            onTertiary: const Color(0xFF10240A),
            tertiaryContainer: const Color(0xFF2B3A10),
            onTertiaryContainer: const Color(0xFFDDF7A6),
            error: const Color(0xFFFF8A80),
            onError: const Color(0xFF2A0805),
            errorContainer: const Color(0xFF3A1714),
            onErrorContainer: const Color(0xFFFFD0CA),
            surface: const Color(0xFF0A0F0D),
            onSurface: const Color(0xFFE7EFEA),
            onSurfaceVariant: const Color(0xFF9FB0A7),
            surfaceDim: const Color(0xFF070B09),
            surfaceBright: const Color(0xFF202B26),
            surfaceContainerLowest: const Color(0xFF070B09),
            surfaceContainerLow: const Color(0xFF111815),
            surfaceContainer: const Color(0xFF151D19),
            surfaceContainerHigh: const Color(0xFF19231F),
            surfaceContainerHighest: const Color(0xFF202B26),
            outline: const Color(0xFF64766C),
            outlineVariant: const Color(0xFF25322C),
            inverseSurface: const Color(0xFFE7EFEA),
            onInverseSurface: const Color(0xFF15221D),
            inversePrimary: const Color(0xFF08775A),
            shadow: const Color(0xFF000000),
            surfaceTint: Colors.transparent,
          );
  }

  /// Plus Jakarta Sans with tighter, heavier headings.
  static TextTheme _textTheme(TextTheme base, ColorScheme scheme) {
    final TextTheme t = base.apply(
      fontFamily: fontFamily,
      bodyColor: scheme.onSurface,
      displayColor: scheme.onSurface,
    );
    TextStyle? heavy(TextStyle? style, FontWeight weight, double spacing) =>
        style?.copyWith(fontWeight: weight, letterSpacing: spacing);
    return t.copyWith(
      displayLarge: heavy(t.displayLarge, FontWeight.w800, -1),
      displayMedium: heavy(t.displayMedium, FontWeight.w800, -0.8),
      displaySmall: heavy(t.displaySmall, FontWeight.w800, -0.6),
      headlineLarge: heavy(t.headlineLarge, FontWeight.w800, -0.6),
      headlineMedium: heavy(t.headlineMedium, FontWeight.w800, -0.5),
      headlineSmall: heavy(t.headlineSmall, FontWeight.w800, -0.3),
      titleLarge: heavy(t.titleLarge, FontWeight.w700, -0.2),
      titleMedium: heavy(t.titleMedium, FontWeight.w700, 0),
      titleSmall: heavy(t.titleSmall, FontWeight.w700, 0),
      labelLarge: heavy(t.labelLarge, FontWeight.w700, 0.1),
      labelMedium: heavy(t.labelMedium, FontWeight.w600, 0.2),
      labelSmall: heavy(t.labelSmall, FontWeight.w600, 0.3),
    );
  }

  static ThemeData _build(Brightness brightness, {required bool highContrast}) {
    final bool light = brightness == Brightness.light;
    final ColorScheme scheme = _scheme(brightness, highContrast);
    final TextTheme textTheme = _textTheme(
      light ? Typography.material2021().black : Typography.material2021().white,
      scheme,
    );
    // Borders that separate controls and cards: stronger in high contrast.
    // Component styles below set their own size: the base typography has no
    // geometry until Theme.of localizes it.
    final Color border = highContrast ? scheme.outline : scheme.outlineVariant;
    final double borderWidth = highContrast ? 2 : 1;
    // Cards, sheets and dialogs sit on the canvas.
    final Color raised = scheme.surfaceContainerLow;
    final BorderRadius radius = BorderRadius.circular(14);
    final ButtonStyle buttonShape = ButtonStyle(
      minimumSize: const WidgetStatePropertyAll<Size>(Size(64, 52)),
      shape: WidgetStatePropertyAll<OutlinedBorder>(
        RoundedRectangleBorder(borderRadius: radius),
      ),
      padding: const WidgetStatePropertyAll<EdgeInsetsGeometry>(
        EdgeInsets.symmetric(horizontal: 22, vertical: 14),
      ),
      textStyle: WidgetStatePropertyAll<TextStyle?>(
        textTheme.labelLarge?.copyWith(fontSize: 15),
      ),
    );
    OutlineInputBorder inputBorder(Color color, double width) =>
        OutlineInputBorder(
          borderRadius: radius,
          borderSide: BorderSide(color: color, width: width),
        );

    return ThemeData(
      useMaterial3: true,
      colorScheme: scheme,
      brightness: brightness,
      fontFamily: fontFamily,
      textTheme: textTheme,
      scaffoldBackgroundColor: scheme.surface,
      canvasColor: scheme.surface,
      visualDensity: VisualDensity.standard,
      materialTapTargetSize: MaterialTapTargetSize.padded,
      splashFactory: InkSparkle.splashFactory,
      extensions: <ThemeExtension<dynamic>>[
        StatusColors.forScheme(scheme, highContrast: highContrast),
        BrandColors.forScheme(scheme, highContrast: highContrast),
      ],
      pageTransitionsTheme: const PageTransitionsTheme(
        builders: <TargetPlatform, PageTransitionsBuilder>{
          TargetPlatform.android: ReducedMotionPageTransitionsBuilder(
            PredictiveBackPageTransitionsBuilder(),
          ),
          // The Cupertino builder also drives the swipe-back gesture, which
          // stays available with reduced motion because the user controls it.
          TargetPlatform.iOS: CupertinoPageTransitionsBuilder(),
        },
      ),
      appBarTheme: AppBarTheme(
        centerTitle: false,
        backgroundColor: scheme.surface,
        foregroundColor: scheme.onSurface,
        surfaceTintColor: Colors.transparent,
        scrolledUnderElevation: 2,
        shadowColor: scheme.shadow.withValues(alpha: light ? 0.25 : 0.6),
        titleTextStyle: textTheme.titleLarge?.copyWith(
          fontSize: 22,
          fontWeight: FontWeight.w800,
        ),
      ),
      inputDecorationTheme: InputDecorationTheme(
        filled: true,
        fillColor: raised,
        border: inputBorder(scheme.outline, 1),
        enabledBorder: inputBorder(scheme.outline, borderWidth),
        focusedBorder: inputBorder(scheme.primary, 2),
        errorBorder: inputBorder(scheme.error, borderWidth),
        focusedErrorBorder: inputBorder(scheme.error, 2),
        contentPadding: const EdgeInsets.symmetric(
          horizontal: 16,
          vertical: 16,
        ),
        helperMaxLines: 4,
        errorMaxLines: 6,
        hintMaxLines: 2,
      ),
      filledButtonTheme: FilledButtonThemeData(style: buttonShape),
      elevatedButtonTheme: ElevatedButtonThemeData(style: buttonShape),
      outlinedButtonTheme: OutlinedButtonThemeData(
        style: buttonShape.copyWith(
          side: WidgetStatePropertyAll<BorderSide>(
            BorderSide(color: scheme.outline, width: borderWidth),
          ),
          foregroundColor: WidgetStateProperty.resolveWith<Color?>(
            (Set<WidgetState> states) =>
                states.contains(WidgetState.disabled) ? null : scheme.onSurface,
          ),
        ),
      ),
      textButtonTheme: TextButtonThemeData(
        style: buttonShape.copyWith(
          padding: const WidgetStatePropertyAll<EdgeInsetsGeometry>(
            EdgeInsets.symmetric(horizontal: 14, vertical: 12),
          ),
        ),
      ),
      floatingActionButtonTheme: FloatingActionButtonThemeData(
        backgroundColor: scheme.primary,
        foregroundColor: scheme.onPrimary,
        elevation: 3,
        focusElevation: 4,
        hoverElevation: 4,
        highlightElevation: 5,
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(18)),
        extendedTextStyle: textTheme.labelLarge?.copyWith(fontSize: 15),
      ),
      cardTheme: CardThemeData(
        elevation: 0,
        margin: EdgeInsets.zero,
        color: raised,
        clipBehavior: Clip.antiAlias,
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(20),
          side: BorderSide(color: border, width: borderWidth),
        ),
      ),
      navigationBarTheme: NavigationBarThemeData(
        height: 72,
        elevation: 6,
        backgroundColor: raised,
        surfaceTintColor: Colors.transparent,
        shadowColor: scheme.shadow.withValues(alpha: light ? 0.35 : 0.8),
        indicatorColor: scheme.primaryContainer,
        indicatorShape: const StadiumBorder(),
        iconTheme: WidgetStateProperty.resolveWith<IconThemeData?>(
          (Set<WidgetState> states) => IconThemeData(
            size: 24,
            color: states.contains(WidgetState.selected)
                ? scheme.onPrimaryContainer
                : scheme.onSurfaceVariant,
          ),
        ),
        labelTextStyle: WidgetStateProperty.resolveWith<TextStyle?>(
          (Set<WidgetState> states) => states.contains(WidgetState.selected)
              ? textTheme.labelMedium?.copyWith(
                  fontSize: 12,
                  letterSpacing: 0,
                  fontWeight: FontWeight.w800,
                  color: scheme.onSurface,
                )
              : textTheme.labelMedium?.copyWith(
                  fontSize: 12,
                  letterSpacing: 0,
                  color: scheme.onSurfaceVariant,
                ),
        ),
      ),
      chipTheme: ChipThemeData(
        shape: const StadiumBorder(),
        side: BorderSide(color: border, width: borderWidth),
        backgroundColor: raised,
        selectedColor: scheme.primaryContainer,
        labelStyle: textTheme.labelLarge?.copyWith(
          fontSize: 14,
          fontWeight: FontWeight.w600,
        ),
        padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 6),
      ),
      segmentedButtonTheme: SegmentedButtonThemeData(
        style: ButtonStyle(
          shape: const WidgetStatePropertyAll<OutlinedBorder>(StadiumBorder()),
          textStyle: WidgetStatePropertyAll<TextStyle?>(
            textTheme.labelLarge?.copyWith(fontSize: 15),
          ),
        ),
      ),
      tabBarTheme: TabBarThemeData(
        labelColor: scheme.onSurface,
        unselectedLabelColor: scheme.onSurfaceVariant,
        indicatorColor: scheme.primary,
        dividerColor: border,
        labelStyle: textTheme.titleSmall?.copyWith(fontSize: 14),
        unselectedLabelStyle: textTheme.titleSmall?.copyWith(
          fontSize: 14,
          fontWeight: FontWeight.w500,
        ),
      ),
      dialogTheme: DialogThemeData(
        backgroundColor: light
            ? scheme.surfaceContainerLowest
            : scheme.surfaceContainerHigh,
        surfaceTintColor: Colors.transparent,
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(28),
          side: highContrast
              ? BorderSide(color: border, width: borderWidth)
              : BorderSide.none,
        ),
        titleTextStyle: textTheme.titleLarge?.copyWith(
          fontSize: 22,
          fontWeight: FontWeight.w800,
        ),
      ),
      bottomSheetTheme: BottomSheetThemeData(
        backgroundColor: light
            ? scheme.surfaceContainerLowest
            : scheme.surfaceContainerLow,
        modalBackgroundColor: light
            ? scheme.surfaceContainerLowest
            : scheme.surfaceContainerLow,
        surfaceTintColor: Colors.transparent,
        shape: const RoundedRectangleBorder(
          borderRadius: BorderRadius.vertical(top: Radius.circular(28)),
        ),
      ),
      popupMenuTheme: PopupMenuThemeData(
        color: light
            ? scheme.surfaceContainerLowest
            : scheme.surfaceContainerHigh,
        surfaceTintColor: Colors.transparent,
        elevation: 6,
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(16),
          side: BorderSide(color: border, width: borderWidth),
        ),
      ),
      listTileTheme: ListTileThemeData(
        minVerticalPadding: 12,
        minTileHeight: 56,
        contentPadding: const EdgeInsets.symmetric(horizontal: Insets.md),
        iconColor: scheme.onSurfaceVariant,
        titleTextStyle: textTheme.bodyLarge?.copyWith(
          fontSize: 16,
          fontWeight: FontWeight.w600,
        ),
        subtitleTextStyle: textTheme.bodyMedium?.copyWith(
          fontSize: 14,
          color: scheme.onSurfaceVariant,
        ),
      ),
      expansionTileTheme: const ExpansionTileThemeData(
        shape: Border(),
        collapsedShape: Border(),
      ),
      checkboxTheme: CheckboxThemeData(
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(5)),
      ),
      progressIndicatorTheme: ProgressIndicatorThemeData(
        color: scheme.primary,
        linearTrackColor: scheme.surfaceContainerHighest,
        circularTrackColor: Colors.transparent,
        borderRadius: BorderRadius.circular(999),
      ),
      snackBarTheme: SnackBarThemeData(
        behavior: SnackBarBehavior.floating,
        showCloseIcon: true,
        shape: RoundedRectangleBorder(borderRadius: radius),
      ),
      dividerTheme: DividerThemeData(color: border, space: 1),
    );
  }
}

/// Brand surface colors that Material's [ColorScheme] does not provide: the
/// deep "hero" surface behind a screen's headline figure and its accent.
@immutable
class BrandColors extends ThemeExtension<BrandColors> {
  /// Creates the palette.
  const BrandColors({
    required this.hero,
    required this.heroEnd,
    required this.onHero,
    required this.onHeroMuted,
    required this.highlight,
    required this.onHighlight,
    required this.heroBorder,
  });

  /// Palette for [scheme]'s brightness; [highContrast] is a plain
  /// black/white panel with a solid border.
  factory BrandColors.forScheme(
    ColorScheme scheme, {
    bool highContrast = false,
  }) {
    if (highContrast) {
      return const BrandColors(
        hero: Color(0xFF000000),
        heroEnd: Color(0xFF000000),
        onHero: Color(0xFFFFFFFF),
        onHeroMuted: Color(0xFFE6EBEE),
        highlight: Color(0xFFFFFFFF),
        onHighlight: Color(0xFF000000),
        heroBorder: Color(0xFFFFFFFF),
      );
    }
    return scheme.brightness == Brightness.dark
        ? const BrandColors(
            hero: Color(0xFF0C2F27),
            heroEnd: Color(0xFF0F4A3B),
            onHero: Color(0xFFFFFFFF),
            onHeroMuted: Color(0xFFB3D1C5),
            highlight: Color(0xFFC6F16A),
            onHighlight: Color(0xFF10240A),
            heroBorder: Color(0x14FFFFFF),
          )
        : const BrandColors(
            hero: Color(0xFF0A3B30),
            heroEnd: Color(0xFF0C5A47),
            onHero: Color(0xFFFFFFFF),
            onHeroMuted: Color(0xFFB9D6CB),
            highlight: Color(0xFFC6F16A),
            onHighlight: Color(0xFF10240A),
            heroBorder: Color(0x14FFFFFF),
          );
  }

  /// Start of the hero gradient.
  final Color hero;

  /// End of the hero gradient.
  final Color heroEnd;

  /// Text on the hero surface.
  final Color onHero;

  /// Secondary text on the hero surface.
  final Color onHeroMuted;

  /// Accent on the hero surface.
  final Color highlight;

  /// Content on [highlight].
  final Color onHighlight;

  /// Outline of the hero surface.
  final Color heroBorder;

  /// Reads the palette from [context]'s theme.
  static BrandColors of(BuildContext context) {
    final ThemeData theme = Theme.of(context);
    return theme.extension<BrandColors>() ??
        BrandColors.forScheme(theme.colorScheme);
  }

  @override
  BrandColors copyWith({
    Color? hero,
    Color? heroEnd,
    Color? onHero,
    Color? onHeroMuted,
    Color? highlight,
    Color? onHighlight,
    Color? heroBorder,
  }) => BrandColors(
    hero: hero ?? this.hero,
    heroEnd: heroEnd ?? this.heroEnd,
    onHero: onHero ?? this.onHero,
    onHeroMuted: onHeroMuted ?? this.onHeroMuted,
    highlight: highlight ?? this.highlight,
    onHighlight: onHighlight ?? this.onHighlight,
    heroBorder: heroBorder ?? this.heroBorder,
  );

  @override
  BrandColors lerp(BrandColors? other, double t) {
    if (other == null) {
      return this;
    }
    return BrandColors(
      hero: Color.lerp(hero, other.hero, t)!,
      heroEnd: Color.lerp(heroEnd, other.heroEnd, t)!,
      onHero: Color.lerp(onHero, other.onHero, t)!,
      onHeroMuted: Color.lerp(onHeroMuted, other.onHeroMuted, t)!,
      highlight: Color.lerp(highlight, other.highlight, t)!,
      onHighlight: Color.lerp(onHighlight, other.onHighlight, t)!,
      heroBorder: Color.lerp(heroBorder, other.heroBorder, t)!,
    );
  }
}

/// Semantic status colors that Material's [ColorScheme] does not provide.
///
/// Status is never conveyed by color alone: widgets pair these colors with
/// an icon and text (see `StatusLabel`).
@immutable
class StatusColors extends ThemeExtension<StatusColors> {
  /// Creates the palette.
  const StatusColors({
    required this.success,
    required this.onSuccess,
    required this.successContainer,
    required this.onSuccessContainer,
    required this.warning,
    required this.warningContainer,
    required this.onWarningContainer,
  });

  /// Palette tuned for [scheme]'s brightness; [highContrast] uses darker
  /// (light theme) or lighter (dark theme) text and stronger containers.
  factory StatusColors.forScheme(
    ColorScheme scheme, {
    bool highContrast = false,
  }) {
    final bool dark = scheme.brightness == Brightness.dark;
    if (highContrast) {
      return dark
          ? const StatusColors(
              success: Color(0xFFB4F5D6),
              onSuccess: Color(0xFF001A11),
              successContainer: Color(0xFF9BF5CF),
              onSuccessContainer: Color(0xFF001A11),
              warning: Color(0xFFFFE0A8),
              warningContainer: Color(0xFFFFDEA6),
              onWarningContainer: Color(0xFF1C1200),
            )
          : const StatusColors(
              success: Color(0xFF00402F),
              onSuccess: Color(0xFFFFFFFF),
              successContainer: Color(0xFF00402F),
              onSuccessContainer: Color(0xFFFFFFFF),
              warning: Color(0xFF4A3600),
              warningContainer: Color(0xFF4A3600),
              onWarningContainer: Color(0xFFFFFFFF),
            );
    }
    return dark
        ? const StatusColors(
            success: Color(0xFF5FD39A),
            onSuccess: Color(0xFF00382A),
            successContainer: Color(0xFF0F2C1F),
            onSuccessContainer: Color(0xFF9DF0C4),
            warning: Color(0xFFF5B94A),
            warningContainer: Color(0xFF33250B),
            onWarningContainer: Color(0xFFFFD88A),
          )
        : const StatusColors(
            success: Color(0xFF12703F),
            onSuccess: Color(0xFFFFFFFF),
            successContainer: Color(0xFFE6F4EC),
            onSuccessContainer: Color(0xFF0B4A29),
            warning: Color(0xFF8A5100),
            warningContainer: Color(0xFFFDF3E1),
            onWarningContainer: Color(0xFF5C3500),
          );
  }

  /// Text/icon color for positive states on surfaces.
  final Color success;

  /// Content color on [success].
  final Color onSuccess;

  /// Container for positive states.
  final Color successContainer;

  /// Content color on [successContainer].
  final Color onSuccessContainer;

  /// Text/icon color for caution states on surfaces.
  final Color warning;

  /// Container for caution states.
  final Color warningContainer;

  /// Content color on [warningContainer].
  final Color onWarningContainer;

  /// Reads the palette from [context]'s theme.
  static StatusColors of(BuildContext context) {
    final ThemeData theme = Theme.of(context);
    return theme.extension<StatusColors>() ??
        StatusColors.forScheme(theme.colorScheme);
  }

  @override
  StatusColors copyWith({
    Color? success,
    Color? onSuccess,
    Color? successContainer,
    Color? onSuccessContainer,
    Color? warning,
    Color? warningContainer,
    Color? onWarningContainer,
  }) => StatusColors(
    success: success ?? this.success,
    onSuccess: onSuccess ?? this.onSuccess,
    successContainer: successContainer ?? this.successContainer,
    onSuccessContainer: onSuccessContainer ?? this.onSuccessContainer,
    warning: warning ?? this.warning,
    warningContainer: warningContainer ?? this.warningContainer,
    onWarningContainer: onWarningContainer ?? this.onWarningContainer,
  );

  @override
  StatusColors lerp(StatusColors? other, double t) {
    if (other == null) {
      return this;
    }
    return StatusColors(
      success: Color.lerp(success, other.success, t)!,
      onSuccess: Color.lerp(onSuccess, other.onSuccess, t)!,
      successContainer: Color.lerp(
        successContainer,
        other.successContainer,
        t,
      )!,
      onSuccessContainer: Color.lerp(
        onSuccessContainer,
        other.onSuccessContainer,
        t,
      )!,
      warning: Color.lerp(warning, other.warning, t)!,
      warningContainer: Color.lerp(
        warningContainer,
        other.warningContainer,
        t,
      )!,
      onWarningContainer: Color.lerp(
        onWarningContainer,
        other.onWarningContainer,
        t,
      )!,
    );
  }
}

/// Wraps a platform page transition and removes it when the user asked the
/// system to reduce motion (`MediaQuery.disableAnimations`).
class ReducedMotionPageTransitionsBuilder extends PageTransitionsBuilder {
  /// Wraps [delegate].
  const ReducedMotionPageTransitionsBuilder(this.delegate);

  /// The transition used when motion is allowed.
  final PageTransitionsBuilder delegate;

  static bool _reduceMotion(BuildContext context) =>
      MediaQuery.maybeDisableAnimationsOf(context) ?? false;

  @override
  Duration get transitionDuration => delegate.transitionDuration;

  @override
  Duration get reverseTransitionDuration => delegate.reverseTransitionDuration;

  @override
  DelegatedTransitionBuilder? get delegatedTransition {
    final DelegatedTransitionBuilder? inner = delegate.delegatedTransition;
    if (inner == null) {
      return null;
    }
    return (
      BuildContext context,
      Animation<double> animation,
      Animation<double> secondaryAnimation,
      bool allowSnapshotting,
      Widget? child,
    ) => _reduceMotion(context)
        ? child
        : inner(
            context,
            animation,
            secondaryAnimation,
            allowSnapshotting,
            child,
          );
  }

  @override
  Widget buildTransitions<T>(
    PageRoute<T> route,
    BuildContext context,
    Animation<double> animation,
    Animation<double> secondaryAnimation,
    Widget child,
  ) {
    if (_reduceMotion(context)) {
      return child;
    }
    return delegate.buildTransitions<T>(
      route,
      context,
      animation,
      secondaryAnimation,
      child,
    );
  }
}

/// Returns [duration], or zero when the user asked to reduce motion.
Duration motionAware(BuildContext context, Duration duration) =>
    (MediaQuery.maybeDisableAnimationsOf(context) ?? false)
    ? Duration.zero
    : duration;
