import 'dart:math' as math;

import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/communities/application/community_media.dart';

/// One image to show: the file to read and what it shows.
typedef GalleryImage = ({String fileId, String? altText, double? aspect});

/// [images] of a post as gallery images, in order.
List<GalleryImage> galleryOfPost(List<CommunityPostImageDto> images) {
  final List<CommunityPostImageDto> sorted = <CommunityPostImageDto>[...images]
    ..sort(
      (CommunityPostImageDto a, CommunityPostImageDto b) =>
          a.position.compareTo(b.position),
    );
  return <GalleryImage>[
    for (final CommunityPostImageDto i in sorted)
      (
        fileId: i.fileId,
        altText: i.altText,
        aspect: aspectOf(i.width, i.height),
      ),
  ];
}

/// [images] of a reported post as gallery images, in order.
List<GalleryImage> galleryOfReport(List<ModerationReportImageDto> images) {
  final List<ModerationReportImageDto> sorted =
      <ModerationReportImageDto>[...images]..sort(
        (ModerationReportImageDto a, ModerationReportImageDto b) =>
            a.position.compareTo(b.position),
      );
  return <GalleryImage>[
    for (final ModerationReportImageDto i in sorted)
      (fileId: i.fileId, altText: i.altText, aspect: null),
  ];
}

/// Width / height when both are known and positive, else null.
double? aspectOf(int? width, int? height) =>
    width == null || height == null || width <= 0 || height <= 0
    ? null
    : width / height;

/// What screen readers say for image [index] (0-based) of [count]: its
/// alt text, or "Image 2 of 3" when the author gave none.
String imageLabel(
  AppLocalizations l10n,
  GalleryImage image,
  int index,
  int count,
) {
  final String alt = (image.altText ?? '').trim();
  return alt.isNotEmpty ? alt : l10n.postImageNumber(index + 1, count);
}

/// A community image read through a short-lived signed link: a calm
/// placeholder while it loads, the image, or a "try again" button (which
/// asks for a new link). It adds no semantics of its own except the retry
/// button; the caller labels the image.
class CommunityImageView extends ConsumerWidget {
  /// Creates the view of [fileId].
  const CommunityImageView({
    required this.fileId,
    this.fit = BoxFit.cover,
    this.thumbnail = true,
    this.retryLabel,
    super.key,
  });

  /// The image file.
  final String fileId;

  /// How the image fills its box.
  final BoxFit fit;

  /// Decode at the size shown (feeds, thumbnails) rather than full size.
  final bool thumbnail;

  /// Tooltip of the retry button.
  final String? retryLabel;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AsyncValue<Uint8List> bytes = ref.watch(
      communityImageProvider(fileId),
    );
    void retry() => ref.invalidate(communityImageProvider(fileId));
    final Uint8List? data = bytes.value;
    if (data != null) {
      return LayoutBuilder(
        builder: (BuildContext context, BoxConstraints constraints) {
          final double ratio = MediaQuery.devicePixelRatioOf(context);
          final int? cacheWidth = thumbnail && constraints.hasBoundedWidth
              ? math.max(1, (constraints.maxWidth * ratio).round())
              : null;
          return Image.memory(
            data,
            fit: fit,
            width: double.infinity,
            height: double.infinity,
            cacheWidth: cacheWidth,
            gaplessPlayback: true,
            excludeFromSemantics: true,
            errorBuilder: (BuildContext context, Object error, StackTrace? _) =>
                _ImageFailed(onRetry: retry, label: retryLabel),
          );
        },
      );
    }
    if (bytes.hasError && !bytes.isLoading) {
      final ScanProblem? scan = scanProblemIn(bytes.error);
      if (scan != null && scan.mustRemove) {
        return _ImageBlocked(problem: scan);
      }
      return _ImageFailed(onRetry: retry, label: retryLabel, problem: scan);
    }
    return const _ImageLoading();
  }
}

class _ImageLoading extends StatelessWidget {
  const _ImageLoading();

  @override
  Widget build(BuildContext context) => ColoredBox(
    color: Theme.of(context).colorScheme.surfaceContainerHighest,
    child: const Center(
      child: ExcludeSemantics(
        child: SizedBox.square(
          dimension: 24,
          child: CircularProgressIndicator(strokeWidth: 2),
        ),
      ),
    ),
  );
}

class _ImageFailed extends StatelessWidget {
  const _ImageFailed({required this.onRetry, this.label, this.problem});

  final VoidCallback onRetry;
  final String? label;

  /// Still being checked for malware: the retry button says so.
  final ScanProblem? problem;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ColorScheme scheme = Theme.of(context).colorScheme;
    final ScanProblem? scan = problem;
    final String tooltip = label ?? l10n.postImageReload;
    return ColoredBox(
      color: scheme.surfaceContainerHighest,
      child: Center(
        child: IconButton(
          tooltip: scan == null
              ? tooltip
              : '$tooltip. ${scanProblemMessage(l10n, scan)}',
          icon: Icon(
            scan == null ? Icons.refresh : Icons.hourglass_top,
            color: scheme.onSurfaceVariant,
          ),
          onPressed: onRetry,
        ),
      ),
    );
  }
}

/// An image the server will not serve: malware was found, or it could not
/// be checked.
class _ImageBlocked extends StatelessWidget {
  const _ImageBlocked({required this.problem});

  final ScanProblem problem;

  @override
  Widget build(BuildContext context) {
    final ColorScheme scheme = Theme.of(context).colorScheme;
    final String message = scanProblemMessage(context.l10n, problem);
    return ColoredBox(
      color: scheme.surfaceContainerHighest,
      child: Center(
        child: Tooltip(
          message: message,
          child: Semantics(
            label: message,
            child: SizedBox.square(
              dimension: 48,
              child: Icon(Icons.gpp_bad_outlined, color: scheme.error),
            ),
          ),
        ),
      ),
    );
  }
}

/// A post's images: a grid of one to four (one image keeps its shape;
/// several share a 2-column layout), each labelled with its alt text and
/// opening the full-screen viewer. Says when moderators withheld images
/// (`image_count` above the images received), and labels the images of a
/// hidden or removed post that the user still sees (its author, or a
/// moderator).
class PostImageGallery extends StatelessWidget {
  /// Creates the gallery.
  const PostImageGallery({
    required this.images,
    required this.imageCount,
    required this.status,
    super.key,
  });

  /// The images the user may see.
  final List<CommunityPostImageDto> images;

  /// Images on the post.
  final int imageCount;

  /// The post's status (`published`, `hidden`, `removed`, `deleted`).
  final String status;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final List<GalleryImage> gallery = galleryOfPost(images);
    final int withheld = withheldImages(imageCount, gallery.length);
    if (gallery.isEmpty && withheld == 0) {
      return const SizedBox.shrink();
    }
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        if (gallery.isNotEmpty && status == 'hidden')
          _Note(
            child: StatusLabel(
              text: l10n.postImagesHiddenNote,
              tone: StatusTone.caution,
              icon: Icons.visibility_off_outlined,
            ),
          ),
        if (gallery.isNotEmpty && status == 'removed')
          _Note(
            child: StatusLabel(
              text: l10n.postImagesRemovedNote,
              tone: StatusTone.caution,
              icon: Icons.visibility_off_outlined,
            ),
          ),
        if (gallery.isNotEmpty) ImageGrid(images: gallery),
        if (withheld > 0) ...<Widget>[
          if (gallery.isNotEmpty) const SizedBox(height: Insets.xs),
          WithheldImagesNote(count: withheld, removed: status == 'removed'),
        ],
      ],
    );
  }
}

class _Note extends StatelessWidget {
  const _Note({required this.child});

  final Widget child;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.only(bottom: Insets.xs),
    child: Align(alignment: AlignmentDirectional.centerStart, child: child),
  );
}

/// "2 images are hidden by moderators" (or "were removed by moderators"
/// on a removed post), in place of images the user may not see.
class WithheldImagesNote extends StatelessWidget {
  /// Creates the note for [count] images.
  const WithheldImagesNote({
    required this.count,
    this.removed = false,
    super.key,
  });

  /// Images withheld.
  final int count;

  /// Whether the post was removed (rather than hidden) by moderators.
  final bool removed;

  @override
  Widget build(BuildContext context) {
    final ThemeData theme = Theme.of(context);
    return DecoratedBox(
      decoration: BoxDecoration(
        color: theme.colorScheme.surfaceContainerHighest,
        borderRadius: BorderRadius.circular(16),
      ),
      child: Padding(
        padding: const EdgeInsets.all(Insets.sm),
        child: Row(
          children: <Widget>[
            ExcludeSemantics(
              child: Icon(
                Icons.hide_image_outlined,
                color: theme.colorScheme.onSurfaceVariant,
              ),
            ),
            const SizedBox(width: Insets.sm),
            Expanded(
              child: Text(
                removed
                    ? context.l10n.postImagesWithheldRemoved(count)
                    : context.l10n.postImagesWithheld(count),
                style: theme.textTheme.bodyMedium,
              ),
            ),
          ],
        ),
      ),
    );
  }
}

/// One to four images in a grid that keeps the first image's shape when it
/// is alone. Tapping one opens [openImageViewer] at it.
class ImageGrid extends StatelessWidget {
  /// Creates the grid.
  const ImageGrid({required this.images, super.key});

  /// The images, in order (at most [maxPostImages] are shown).
  final List<GalleryImage> images;

  /// Tallest a single image is shown, in logical pixels.
  static const double maxHeight = 480;

  static const double _gap = Insets.xs;

  @override
  Widget build(BuildContext context) {
    final List<GalleryImage> shown = images.take(maxPostImages).toList();
    Widget tile(int i) => _GridTile(images: shown, index: i);
    final Widget grid = switch (shown.length) {
      1 => AspectRatio(
        aspectRatio: (shown.first.aspect ?? 4 / 3).clamp(0.75, 1.91),
        child: tile(0),
      ),
      2 => AspectRatio(
        aspectRatio: 2,
        child: Row(
          children: <Widget>[
            Expanded(child: tile(0)),
            const SizedBox(width: _gap),
            Expanded(child: tile(1)),
          ],
        ),
      ),
      3 => AspectRatio(
        aspectRatio: 3 / 2,
        child: Row(
          children: <Widget>[
            Expanded(child: tile(0)),
            const SizedBox(width: _gap),
            Expanded(
              child: Column(
                children: <Widget>[
                  Expanded(child: tile(1)),
                  const SizedBox(height: _gap),
                  Expanded(child: tile(2)),
                ],
              ),
            ),
          ],
        ),
      ),
      _ => AspectRatio(
        aspectRatio: 4 / 3,
        child: Column(
          children: <Widget>[
            for (int row = 0; row < 2; row++) ...<Widget>[
              if (row > 0) const SizedBox(height: _gap),
              Expanded(
                child: Row(
                  children: <Widget>[
                    Expanded(child: tile(row * 2)),
                    const SizedBox(width: _gap),
                    Expanded(child: tile(row * 2 + 1)),
                  ],
                ),
              ),
            ],
          ],
        ),
      ),
    };
    return ConstrainedBox(
      constraints: const BoxConstraints(maxHeight: maxHeight),
      child: grid,
    );
  }
}

class _GridTile extends StatelessWidget {
  const _GridTile({required this.images, required this.index});

  final List<GalleryImage> images;
  final int index;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final GalleryImage image = images[index];
    return ImageTile(
      image: image,
      label: imageLabel(l10n, image, index, images.length),
      retryLabel: l10n.postImageReloadNumber(index + 1),
      onTap: () => openImageViewer(context, images, initialIndex: index),
    );
  }
}

/// One image that opens something when tapped, with its label read by
/// screen readers ("image", the alt text, "double tap to open").
class ImageTile extends StatelessWidget {
  /// Creates the tile.
  const ImageTile({
    required this.image,
    required this.label,
    required this.onTap,
    this.retryLabel,
    super.key,
  });

  /// The image.
  final GalleryImage image;

  /// Screen-reader label (alt text or "Image 2 of 3").
  final String label;

  /// Tooltip of the retry button when it cannot be loaded.
  final String? retryLabel;

  /// Opens the image.
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return Semantics(
      container: true,
      image: true,
      label: label,
      onTapHint: l10n.postImageOpen,
      child: ClipRRect(
        borderRadius: BorderRadius.circular(14),
        child: Material(
          type: MaterialType.transparency,
          child: InkWell(
            onTap: onTap,
            child: CommunityImageView(
              fileId: image.fileId,
              retryLabel: retryLabel,
            ),
          ),
        ),
      ),
    );
  }
}

/// Small square thumbnails of a reported post's images (moderators), each
/// opening the viewer.
class ReportedImages extends StatelessWidget {
  /// Creates the strip.
  const ReportedImages({required this.images, super.key});

  /// The reported post's images.
  final List<ModerationReportImageDto> images;

  /// Side of a thumbnail.
  static const double size = 72;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final List<GalleryImage> gallery = galleryOfReport(images);
    if (gallery.isEmpty) {
      return const SizedBox.shrink();
    }
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        Text(
          l10n.moderationReportImages(gallery.length),
          style: Theme.of(context).textTheme.labelLarge,
        ),
        const SizedBox(height: Insets.xs),
        Wrap(
          spacing: Insets.xs,
          runSpacing: Insets.xs,
          children: <Widget>[
            for (int i = 0; i < gallery.length; i++)
              SizedBox.square(
                dimension: size,
                child: ImageTile(
                  image: gallery[i],
                  label: imageLabel(l10n, gallery[i], i, gallery.length),
                  retryLabel: l10n.postImageReloadNumber(i + 1),
                  onTap: () =>
                      openImageViewer(context, gallery, initialIndex: i),
                ),
              ),
          ],
        ),
      ],
    );
  }
}

/// Opens [images] full screen at [initialIndex].
Future<void> openImageViewer(
  BuildContext context,
  List<GalleryImage> images, {
  int initialIndex = 0,
}) => Navigator.of(context, rootNavigator: true).push<void>(
  MaterialPageRoute<void>(
    fullscreenDialog: true,
    builder: (BuildContext _) =>
        ImageViewerScreen(images: images, initialIndex: initialIndex),
  ),
);

/// Images full screen: swipe (or the previous / next buttons) between
/// them, pinch to zoom, the alt text as a caption, and a close button.
class ImageViewerScreen extends StatefulWidget {
  /// Creates the viewer.
  const ImageViewerScreen({
    required this.images,
    this.initialIndex = 0,
    super.key,
  });

  /// The images, in order.
  final List<GalleryImage> images;

  /// The image shown first.
  final int initialIndex;

  @override
  State<ImageViewerScreen> createState() => _ImageViewerScreenState();
}

class _ImageViewerScreenState extends State<ImageViewerScreen> {
  late int _index = widget.initialIndex.clamp(0, widget.images.length - 1);
  late final PageController _pages = PageController(initialPage: _index);

  @override
  void dispose() {
    _pages.dispose();
    super.dispose();
  }

  void _go(int index) {
    final bool reduceMotion = MediaQuery.disableAnimationsOf(context);
    if (reduceMotion) {
      _pages.jumpToPage(index);
    } else {
      _pages.animateToPage(
        index,
        duration: const Duration(milliseconds: 250),
        curve: Curves.easeOut,
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final int count = widget.images.length;
    final GalleryImage current = widget.images[_index];
    final String alt = (current.altText ?? '').trim();
    const Color onDark = Colors.white;
    return Scaffold(
      backgroundColor: Colors.black,
      appBar: AppBar(
        backgroundColor: Colors.black,
        foregroundColor: onDark,
        leading: IconButton(
          tooltip: l10n.actionClose,
          icon: const Icon(Icons.close),
          onPressed: () => Navigator.of(context).pop(),
        ),
        title: Semantics(
          liveRegion: true,
          child: Text(l10n.postImageNumber(_index + 1, count)),
        ),
      ),
      body: Column(
        children: <Widget>[
          Expanded(
            child: PageView.builder(
              controller: _pages,
              itemCount: count,
              onPageChanged: (int i) => setState(() => _index = i),
              itemBuilder: (BuildContext context, int i) => Semantics(
                image: true,
                label: imageLabel(l10n, widget.images[i], i, count),
                child: InteractiveViewer(
                  maxScale: 5,
                  child: Center(
                    child: CommunityImageView(
                      fileId: widget.images[i].fileId,
                      fit: BoxFit.contain,
                      thumbnail: false,
                      retryLabel: l10n.postImageReloadNumber(i + 1),
                    ),
                  ),
                ),
              ),
            ),
          ),
          SafeArea(
            top: false,
            child: ConstrainedBox(
              constraints: BoxConstraints(
                maxHeight: MediaQuery.sizeOf(context).height * 0.35,
              ),
              child: SingleChildScrollView(
                padding: const EdgeInsets.all(Insets.md),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: <Widget>[
                    if (count > 1)
                      Row(
                        mainAxisAlignment: MainAxisAlignment.spaceBetween,
                        children: <Widget>[
                          IconButton(
                            tooltip: l10n.postImagePrevious,
                            color: onDark,
                            icon: const Icon(Icons.chevron_left),
                            onPressed: _index > 0
                                ? () => _go(_index - 1)
                                : null,
                          ),
                          IconButton(
                            tooltip: l10n.postImageNext,
                            color: onDark,
                            icon: const Icon(Icons.chevron_right),
                            onPressed: _index < count - 1
                                ? () => _go(_index + 1)
                                : null,
                          ),
                        ],
                      ),
                    // The page already reads the alt text; the caption is
                    // for sighted users.
                    ExcludeSemantics(
                      child: Text(
                        alt.isNotEmpty ? alt : l10n.postImageNoAlt,
                        style: theme.textTheme.bodyLarge?.copyWith(
                          color: onDark,
                          fontStyle: alt.isNotEmpty ? null : FontStyle.italic,
                        ),
                      ),
                    ),
                  ],
                ),
              ),
            ),
          ),
        ],
      ),
    );
  }
}
