import 'package:flutter/material.dart';

/// Montra's mark: a rounded square with an "M" stroke, the same drawing as
/// the web portal's logo. Decorative; pair it with the app name in text.
class BrandMark extends StatelessWidget {
  /// Creates the mark.
  const BrandMark({
    this.size = 48,
    this.background,
    this.foreground,
    super.key,
  });

  /// Width and height.
  final double size;

  /// Square color (defaults to the theme's primary).
  final Color? background;

  /// Stroke color (defaults to the theme's on-primary).
  final Color? foreground;

  @override
  Widget build(BuildContext context) {
    final ColorScheme scheme = Theme.of(context).colorScheme;
    return ExcludeSemantics(
      child: SizedBox.square(
        dimension: size,
        child: CustomPaint(
          painter: _BrandMarkPainter(
            background: background ?? scheme.primary,
            foreground: foreground ?? scheme.onPrimary,
          ),
        ),
      ),
    );
  }
}

class _BrandMarkPainter extends CustomPainter {
  const _BrandMarkPainter({required this.background, required this.foreground});

  final Color background;
  final Color foreground;

  @override
  void paint(Canvas canvas, Size size) {
    // Drawn on a 32-unit grid (the web logo's viewBox).
    final double u = size.width / 32;
    canvas.drawRRect(
      RRect.fromRectAndRadius(Offset.zero & size, Radius.circular(10 * u)),
      Paint()..color = background,
    );
    final Path m = Path()
      ..moveTo(8.5 * u, 22.5 * u)
      ..lineTo(8.5 * u, 10.5 * u)
      ..lineTo(16 * u, 18 * u)
      ..lineTo(23.5 * u, 10.5 * u)
      ..lineTo(23.5 * u, 22.5 * u);
    canvas.drawPath(
      m,
      Paint()
        ..color = foreground
        ..style = PaintingStyle.stroke
        ..strokeWidth = 3 * u
        ..strokeCap = StrokeCap.round
        ..strokeJoin = StrokeJoin.round,
    );
  }

  @override
  bool shouldRepaint(_BrandMarkPainter oldDelegate) =>
      oldDelegate.background != background ||
      oldDelegate.foreground != foreground;
}
