import 'dart:async';
import 'dart:math' as math;

import 'package:dio/dio.dart' show CancelToken;
import 'package:flutter/material.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/files/file_policy.dart';
import 'package:montra_mobile/core/files/file_source.dart';
import 'package:montra_mobile/core/files/file_uploader.dart';
import 'package:montra_mobile/core/files/file_widgets.dart';
import 'package:montra_mobile/core/formatting/file_size.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/communities/application/community_media.dart';
import 'package:montra_mobile/features/communities/data/communities_api.dart';
import 'package:montra_mobile/features/communities/presentation/community_images.dart';

/// Where an image in the composer is.
enum ComposerImageState {
  /// Being prepared and uploaded.
  uploading,

  /// Uploaded; the server's malware scan is still running (posting waits
  /// for it, up to [PostImagesController.scanWait]).
  checking,

  /// Uploaded (or already on the post being edited).
  ready,

  /// The upload failed, or the image is blocked (malware, or it could not
  /// be checked); it can be tried again ([ComposerImage.canRetry]) or
  /// removed.
  failed,
}

/// One image in the post composer: a photo being uploaded as
/// `community_media`, or an image already on the post being edited.
class ComposerImage {
  ComposerImage._({
    required this.key,
    this.picked,
    this.fileId,
    String? altText,
    this.state = ComposerImageState.uploading,
  }) : alt = TextEditingController(text: altText ?? '');

  /// Stable identity in the list (for widget keys).
  final int key;

  /// The picked photo (new images); its bytes are the thumbnail.
  final PickedFile? picked;

  /// The uploaded file, once ready.
  String? fileId;

  /// The alt text being written.
  final TextEditingController alt;

  /// Where it is.
  ComposerImageState state;

  /// Upload step while [ComposerImageState.uploading].
  UploadStage stage = UploadStage.checking;

  /// Share of bytes sent while sending.
  double? sent;

  /// Why the upload failed.
  Object? uploadError;

  /// The malware scan's verdict when it blocks this image.
  ScanProblem? scanProblem;

  /// The server's answer about this image when posting (already localized).
  String? fileError;

  /// The server's answer about the alt text (already localized).
  String? altError;

  /// Uploaded from this composer and not yet on a post: deleted when it is
  /// removed or the composer is left without posting.
  bool uploadedHere = false;

  CancelToken? _cancel;

  /// The alt text to send, or null when empty.
  String? get altText => alt.text.trim().isEmpty ? null : alt.text.trim();

  /// Whether "try again" uploads the photo again: a failed upload of a
  /// photo picked here, except one that can never be accepted (malware, a
  /// file the app or server refuses, a photo still carrying its location).
  bool get canRetry {
    if (state != ComposerImageState.failed ||
        picked == null ||
        scanProblem == ScanProblem.infected) {
      return false;
    }
    final Object? error = uploadError;
    return !(error is FileRejected ||
        error is NotAnImage ||
        error is ApiException &&
            error.code == ErrorObjectCode.unsupportedMediaType);
  }
}

/// The images of a post being written: picks are uploaded right away (one
/// upload each, through the uploader's `ImagePreparer`, which scales photos
/// down and removes their location), and can be reordered, described and
/// removed. While the server scans an upload for malware the image shows
/// "Checking for malware" and its state is polled ([scanPoll], for at most
/// [scanWait]; after that posting lets the server answer). Images uploaded
/// here and never posted are deleted when they are removed or the composer
/// closes.
class PostImagesController extends ChangeNotifier {
  /// Creates the controller over [uploader] and [api], starting with the
  /// [initial] images of the post being edited.
  PostImagesController({
    required this._uploader,
    required this._api,
    List<CommunityPostImageDto> initial = const <CommunityPostImageDto>[],
    this.scanPoll = const Duration(seconds: 2),
    this.scanWait = const Duration(seconds: 60),
  }) {
    final List<CommunityPostImageDto> sorted =
        <CommunityPostImageDto>[...initial]..sort(
          (CommunityPostImageDto a, CommunityPostImageDto b) =>
              a.position.compareTo(b.position),
        );
    for (final CommunityPostImageDto image in sorted) {
      _images.add(
        ComposerImage._(
          key: _nextKey++,
          fileId: image.fileId,
          altText: image.altText,
          state: ComposerImageState.ready,
        ),
      );
    }
    _original = <(String, String?)>[
      for (final ComposerImage i in _images) (i.fileId!, i.altText),
    ];
  }

  final FileUploader _uploader;
  final CommunitiesApi _api;

  /// How often a scanned upload's state is asked for.
  final Duration scanPoll;

  /// How long posting waits for a malware scan before letting the server
  /// answer (`file_scan_pending` is then shown on the image).
  final Duration scanWait;
  final List<ComposerImage> _images = <ComposerImage>[];
  late final List<(String, String?)> _original;
  final Set<Timer> _timers = <Timer>{};
  int _nextKey = 0;
  bool _disposed = false;

  /// Problem with the images as a whole (for example "too many").
  String? sectionError;

  /// The images, in order.
  List<ComposerImage> get images => List<ComposerImage>.unmodifiable(_images);

  /// How many more images fit.
  int get room => math.max(0, maxPostImages - _images.length);

  /// Whether an upload or its malware scan is running (posting waits for
  /// it).
  bool get uploading => _images.any(
    (ComposerImage i) =>
        i.state == ComposerImageState.uploading ||
        i.state == ComposerImageState.checking,
  );

  /// Whether an image failed to upload.
  bool get hasFailed =>
      _images.any((ComposerImage i) => i.state == ComposerImageState.failed);

  /// Whether the images (order or alt text) differ from the post's.
  bool get changed {
    if (_images.length != _original.length) {
      return true;
    }
    for (int i = 0; i < _images.length; i++) {
      if (_images[i].fileId != _original[i].$1 ||
          _images[i].altText != _original[i].$2) {
        return true;
      }
    }
    return false;
  }

  /// The images to send (all ready), in order.
  List<CommunityPostImageInput> get inputs => <CommunityPostImageInput>[
    for (final ComposerImage i in _images)
      if (i.fileId != null)
        CommunityPostImageInput(fileId: i.fileId!, altText: i.altText),
  ];

  /// Adds [files] (as many as fit) and starts uploading them. Returns how
  /// many did not fit.
  int add(List<PickedFile> files) {
    final int fit = math.min(room, files.length);
    for (final PickedFile file in files.take(fit)) {
      final ComposerImage image = ComposerImage._(
        key: _nextKey++,
        picked: file,
      );
      _images.add(image);
      unawaited(_upload(image));
    }
    sectionError = null;
    notifyListeners();
    return files.length - fit;
  }

  /// Tries a failed upload again (a new upload; one that could not be
  /// checked for malware is replaced).
  void retry(ComposerImage image) {
    if (!image.canRetry) {
      return;
    }
    final String? old = image.fileId;
    if (old != null && image.uploadedHere) {
      _discard(old);
    }
    image
      ..fileId = null
      ..uploadedHere = false;
    unawaited(_upload(image));
  }

  Future<void> _upload(ComposerImage image) async {
    final PickedFile? file = image.picked;
    if (file == null) {
      return;
    }
    final CancelToken cancel = CancelToken();
    image
      .._cancel = cancel
      ..state = ComposerImageState.uploading
      ..stage = UploadStage.checking
      ..sent = null
      ..uploadError = null
      ..scanProblem = null
      ..fileError = null;
    notifyListeners();
    try {
      final FileDto uploaded = await _uploader.upload(
        file,
        UploadPurpose.communityMedia,
        cancelToken: cancel,
        onStage: (UploadStage stage) {
          image.stage = stage;
          _notify();
        },
        onProgress: (double sent) {
          image.sent = sent;
          _notify();
        },
      );
      if (_disposed || !_images.contains(image)) {
        // Removed (or the composer closed) while it was uploading.
        _discard(uploaded.id);
        return;
      }
      image
        ..fileId = uploaded.id
        ..uploadedHere = true;
      _applyFileState(image, uploadedImageState(uploaded.status));
    } on Object catch (error) {
      if (_disposed || cancel.isCancelled || !_images.contains(image)) {
        return;
      }
      image
        ..state = ComposerImageState.failed
        ..uploadError = error;
    } finally {
      image._cancel = null;
    }
    _notify();
    if (image.state == ComposerImageState.checking) {
      await _awaitScan(image, cancel);
    }
  }

  /// Waits [duration] on a timer that [dispose] cancels.
  Future<void> _sleep(Duration duration) {
    final Completer<void> done = Completer<void>();
    late final Timer timer;
    timer = Timer(duration, () {
      _timers.remove(timer);
      done.complete();
    });
    _timers.add(timer);
    return done.future;
  }

  void _applyFileState(ComposerImage image, UploadedImageState state) {
    switch (state) {
      case UploadedImageState.checking:
        image.state = ComposerImageState.checking;
      case UploadedImageState.ready:
        image.state = ComposerImageState.ready;
      case UploadedImageState.infected:
        image
          ..state = ComposerImageState.failed
          ..scanProblem = ScanProblem.infected;
      case UploadedImageState.unusable:
        image
          ..state = ComposerImageState.failed
          ..uploadError = const NotAnImage();
    }
  }

  /// Polls [image]'s file until its malware scan is done, it is removed or
  /// [scanWait] has passed (then posting lets the server answer).
  Future<void> _awaitScan(ComposerImage image, CancelToken cancel) async {
    final String? id = image.fileId;
    if (id == null) {
      return;
    }
    // Counted in polls rather than wall time (one poll per [scanPoll]).
    final int polls = math.max(
      1,
      scanWait.inMilliseconds ~/ math.max(1, scanPoll.inMilliseconds),
    );
    int asked = 0;
    while (!_disposed &&
        !cancel.isCancelled &&
        _images.contains(image) &&
        image.fileId == id &&
        image.state == ComposerImageState.checking) {
      if (asked++ >= polls) {
        image.state = ComposerImageState.ready;
        break;
      }
      await _sleep(scanPoll);
      if (_disposed || cancel.isCancelled || !_images.contains(image)) {
        return;
      }
      try {
        final FileDto file = await _api.uploadStatus(id);
        if (image.fileId == id && image.state == ComposerImageState.checking) {
          _applyFileState(image, uploadedImageState(file.status));
        }
      } on ApiException catch (error) {
        final ScanProblem? problem = scanProblemIn(error);
        if (problem != null && problem.mustRemove && image.fileId == id) {
          image
            ..state = ComposerImageState.failed
            ..scanProblem = problem;
        }
        // Otherwise (offline, a hiccup) keep asking until scanWait.
      }
    }
    _notify();
  }

  /// Moves the image at [from] to [to].
  void move(int from, int to) {
    if (from < 0 || from >= _images.length || to < 0 || to >= _images.length) {
      return;
    }
    _images.insert(to, _images.removeAt(from));
    notifyListeners();
  }

  /// Removes [image] (an upload in progress is stopped; one uploaded here is
  /// deleted).
  void remove(ComposerImage image) {
    if (!_images.remove(image)) {
      return;
    }
    image._cancel?.cancel();
    final String? id = image.fileId;
    if (id != null && image.uploadedHere) {
      _discard(id);
    }
    sectionError = null;
    notifyListeners();
    // The alt text field may still be on screen for this frame.
    WidgetsBinding.instance.addPostFrameCallback((_) => image.alt.dispose());
  }

  /// Clears the server's answers before posting again.
  void clearErrors() {
    sectionError = null;
    for (final ComposerImage i in _images) {
      i
        ..fileError = null
        ..altError = null;
    }
    notifyListeners();
  }

  /// Puts the server's answer about images on the images it is about:
  /// `body.images[i].file_id` / `.alt_text` details (i is the position
  /// sent), coded answers naming a `file_id`, and `body.images` itself.
  /// Returns whether anything was about images.
  bool applyServerErrors(AppLocalizations l10n, ApiException error) {
    final List<ComposerImage> sent = <ComposerImage>[
      for (final ComposerImage i in _images)
        if (i.fileId != null) i,
    ];
    bool any = false;
    for (final Detail detail in error.details) {
      final String field = detail.field ?? '';
      final Match? indexed = RegExp(
        r'^body\.images\[(\d+)\]\.(file_id|alt_text)$',
      ).firstMatch(field);
      final String message = detailMessage(l10n, detail);
      if (indexed != null) {
        final int index = int.parse(indexed.group(1)!);
        if (index < sent.length) {
          if (indexed.group(2) == 'alt_text') {
            sent[index].altError ??= message;
          } else {
            sent[index].fileError ??= message;
          }
          any = true;
        }
        continue;
      }
      if (field == 'body.images' || field.startsWith('body.images[')) {
        sectionError ??= detail.code == 'too_many'
            ? l10n.postImagesTooMany(
                int.tryParse(detail.params?['max'] ?? '') ?? maxPostImages,
              )
            : message;
        any = true;
        continue;
      }
      final String? fileId = detail.params?['file_id'];
      if (fileId != null) {
        final ScanProblem? scan = scanProblemOf(detail.code);
        for (final ComposerImage i in sent) {
          if (i.fileId != fileId) {
            continue;
          }
          any = true;
          if (scan != null && scan.mustRemove) {
            // Blocked for good: it has to be removed (or uploaded again
            // when it could not be checked).
            i
              ..state = ComposerImageState.failed
              ..scanProblem = scan;
          } else {
            i.fileError ??= message;
          }
        }
      }
    }
    notifyListeners();
    return any;
  }

  /// The images are on the post now: nothing is deleted when leaving.
  void markPosted() {
    for (final ComposerImage i in _images) {
      i.uploadedHere = false;
    }
  }

  void _discard(String fileId) {
    unawaited(_api.deleteUpload(fileId).catchError((Object _) {}));
  }

  void _notify() {
    if (!_disposed) {
      notifyListeners();
    }
  }

  @override
  void dispose() {
    _disposed = true;
    for (final Timer t in _timers) {
      t.cancel();
    }
    _timers.clear();
    for (final ComposerImage i in _images) {
      i._cancel?.cancel();
      final String? id = i.fileId;
      if (id != null && i.uploadedHere) {
        _discard(id);
      }
      i.alt.dispose();
    }
    super.dispose();
  }
}

/// The composer's images section: what can be added, each image with its
/// thumbnail, upload state, alt text and move / remove buttons, and the
/// "Add images" button.
class PostImagesSection extends StatelessWidget {
  /// Creates the section.
  const PostImagesSection({
    required this.controller,
    required this.onAdd,
    super.key,
  });

  /// The images.
  final PostImagesController controller;

  /// Asks for photos to add.
  final VoidCallback onAdd;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final List<ComposerImage> images = controller.images;
    final String? error = controller.sectionError;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        SectionHeading(l10n.postImagesHeading),
        const SizedBox(height: Insets.xs),
        Text(
          l10n.postImagesHelp(
            maxPostImages,
            formatFileSize(l10n, UploadPurpose.communityMedia.maxBytes),
          ),
          style: theme.textTheme.bodySmall,
        ),
        if (error != null) ...<Widget>[
          const SizedBox(height: Insets.xs),
          Semantics(
            liveRegion: true,
            child: Text(
              error,
              style: theme.textTheme.bodySmall?.copyWith(
                color: theme.colorScheme.error,
              ),
            ),
          ),
        ],
        const SizedBox(height: Insets.sm),
        for (int i = 0; i < images.length; i++)
          _ComposerImageCard(
            key: ValueKey<int>(images[i].key),
            image: images[i],
            index: i,
            count: images.length,
            onUp: i > 0 ? () => controller.move(i, i - 1) : null,
            onDown: i < images.length - 1
                ? () => controller.move(i, i + 1)
                : null,
            onRemove: () => controller.remove(images[i]),
            onRetry: () => controller.retry(images[i]),
          ),
        Align(
          alignment: AlignmentDirectional.centerStart,
          child: OutlinedButton.icon(
            onPressed: controller.room > 0 ? onAdd : null,
            icon: const Icon(Icons.add_photo_alternate_outlined),
            label: Text(l10n.postImagesAdd),
          ),
        ),
        if (controller.room == 0) ...<Widget>[
          const SizedBox(height: Insets.xs),
          Text(
            l10n.postImagesLimitReached(maxPostImages),
            style: theme.textTheme.bodySmall,
          ),
        ],
      ],
    );
  }
}

class _ComposerImageCard extends StatelessWidget {
  const _ComposerImageCard({
    required this.image,
    required this.index,
    required this.count,
    required this.onUp,
    required this.onDown,
    required this.onRemove,
    required this.onRetry,
    super.key,
  });

  final ComposerImage image;
  final int index;
  final int count;
  final VoidCallback? onUp;
  final VoidCallback? onDown;
  final VoidCallback onRemove;
  final VoidCallback onRetry;

  static const double _thumb = 80;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final int number = index + 1;
    final String? fileError = image.fileError;
    return Card(
      margin: const EdgeInsets.only(bottom: Insets.sm),
      child: Padding(
        padding: const EdgeInsets.fromLTRB(
          Insets.md,
          Insets.sm,
          Insets.xs,
          Insets.xs,
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: <Widget>[
            Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                ExcludeSemantics(
                  child: SizedBox.square(
                    dimension: _thumb,
                    child: ClipRRect(
                      borderRadius: BorderRadius.circular(14),
                      child: _Thumbnail(image: image, size: _thumb),
                    ),
                  ),
                ),
                const SizedBox(width: Insets.sm),
                Expanded(
                  child: Padding(
                    padding: const EdgeInsetsDirectional.only(end: Insets.sm),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: <Widget>[
                        Text(
                          l10n.postImageNumber(number, count),
                          style: theme.textTheme.labelLarge,
                        ),
                        const SizedBox(height: Insets.xs),
                        _UploadState(image: image),
                      ],
                    ),
                  ),
                ),
              ],
            ),
            if (fileError != null) ...<Widget>[
              const SizedBox(height: Insets.xs),
              Semantics(
                liveRegion: true,
                child: Text(
                  fileError,
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: theme.colorScheme.error,
                  ),
                ),
              ),
            ],
            const SizedBox(height: Insets.sm),
            Padding(
              padding: const EdgeInsetsDirectional.only(end: Insets.sm),
              child: ValueListenableBuilder<TextEditingValue>(
                valueListenable: image.alt,
                builder: (BuildContext context, TextEditingValue value, _) {
                  final bool empty = value.text.trim().isEmpty;
                  return TextField(
                    controller: image.alt,
                    maxLength: CommunityPostImageInput.altTextMaxLength,
                    minLines: 1,
                    maxLines: 4,
                    textCapitalization: TextCapitalization.sentences,
                    decoration: InputDecoration(
                      labelText: l10n.postImageAltLabel(number),
                      hintText: l10n.postImageAltHint,
                      hintMaxLines: 3,
                      helperText: empty
                          ? l10n.postImageAltMissing
                          : l10n.postImageAltHelp,
                      helperMaxLines: 4,
                      errorText: image.altError,
                      errorMaxLines: 3,
                    ),
                  );
                },
              ),
            ),
            Wrap(
              alignment: WrapAlignment.end,
              crossAxisAlignment: WrapCrossAlignment.center,
              children: <Widget>[
                if (image.canRetry)
                  TextButton.icon(
                    onPressed: onRetry,
                    icon: const Icon(Icons.refresh),
                    label: Text(
                      l10n.actionRetry,
                      semanticsLabel: l10n.postImageRetry(number),
                    ),
                  ),
                IconButton(
                  tooltip: l10n.postImageMoveUp(number),
                  icon: const Icon(Icons.arrow_upward),
                  onPressed: onUp,
                ),
                IconButton(
                  tooltip: l10n.postImageMoveDown(number),
                  icon: const Icon(Icons.arrow_downward),
                  onPressed: onDown,
                ),
                IconButton(
                  tooltip: l10n.postImageRemove(number),
                  icon: const Icon(Icons.delete_outline),
                  onPressed: onRemove,
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

class _Thumbnail extends StatelessWidget {
  const _Thumbnail({required this.image, required this.size});

  final ComposerImage image;
  final double size;

  @override
  Widget build(BuildContext context) {
    final PickedFile? picked = image.picked;
    final String? fileId = image.fileId;
    if (picked != null) {
      final ColorScheme scheme = Theme.of(context).colorScheme;
      return Image.memory(
        picked.bytes,
        fit: BoxFit.cover,
        cacheWidth: (size * MediaQuery.devicePixelRatioOf(context)).round(),
        excludeFromSemantics: true,
        errorBuilder: (BuildContext context, Object error, StackTrace? _) =>
            ColoredBox(
              color: scheme.surfaceContainerHighest,
              child: Icon(Icons.image_outlined, color: scheme.onSurfaceVariant),
            ),
      );
    }
    if (fileId != null) {
      return CommunityImageView(fileId: fileId);
    }
    return const SizedBox.shrink();
  }
}

class _UploadState extends StatelessWidget {
  const _UploadState({required this.image});

  final ComposerImage image;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    switch (image.state) {
      case ComposerImageState.uploading:
        final double? sent = image.stage == UploadStage.sending
            ? image.sent
            : null;
        return Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: <Widget>[
            Semantics(
              liveRegion: true,
              child: Text(
                uploadStageText(l10n, image.stage, sent: sent),
                style: theme.textTheme.bodySmall,
              ),
            ),
            const SizedBox(height: Insets.xs),
            ExcludeSemantics(child: LinearProgressIndicator(value: sent)),
          ],
        );
      case ComposerImageState.checking:
        return Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: <Widget>[
            Semantics(
              liveRegion: true,
              child: Text(
                l10n.postImageChecking,
                style: theme.textTheme.bodySmall,
              ),
            ),
            const SizedBox(height: Insets.xs),
            const ExcludeSemantics(child: LinearProgressIndicator()),
          ],
        );
      case ComposerImageState.ready:
        return Align(
          alignment: AlignmentDirectional.centerStart,
          child: image.picked == null
              ? StatusLabel(
                  text: l10n.postImageOnPost,
                  icon: Icons.image_outlined,
                )
              : StatusLabel(
                  text: l10n.postImageUploaded,
                  tone: StatusTone.positive,
                  icon: Icons.cloud_done_outlined,
                ),
        );
      case ComposerImageState.failed:
        final ScanProblem? scan = image.scanProblem;
        return Semantics(
          liveRegion: true,
          child: Text(
            scan != null
                ? scanProblemMessage(l10n, scan)
                : describeError(l10n, image.uploadError ?? const NotAnImage()),
            style: theme.textTheme.bodySmall?.copyWith(
              color: theme.colorScheme.error,
            ),
          ),
        );
    }
  }
}
