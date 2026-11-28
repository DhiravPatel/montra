import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart'
    show FutureProviderFamily, KeepAliveLink;
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/files/file_export.dart';

/// Most images a community post carries (`MaxPostImages` on the server;
/// the contract's `maxItems` of `CommunityPostInput.images`).
const int maxPostImages = 4;

/// How long a community image stays in memory after no screen shows it,
/// so scrolling a feed back and forth does not download it again.
const Duration communityImageCacheTime = Duration(minutes: 3);

/// Why the server will not use or serve a file yet (malware scanning, 409
/// CONFLICT `file_scan_pending`, `file_infected` or `file_scan_failed`).
enum ScanProblem {
  /// Still being checked: try again in a moment.
  pending('file_scan_pending'),

  /// Malware was found: the file is blocked for good.
  infected('file_infected'),

  /// It could not be checked: it has to be uploaded again.
  failed('file_scan_failed');

  const ScanProblem(this.code);

  /// The error detail code.
  final String code;

  /// Whether the image has to be removed (it will never be usable).
  bool get mustRemove => this != ScanProblem.pending;
}

/// The scan problem a detail [code] names, or null.
ScanProblem? scanProblemOf(String? code) {
  for (final ScanProblem p in ScanProblem.values) {
    if (p.code == code) {
      return p;
    }
  }
  return null;
}

/// What to tell the user about [problem] (still checking, blocked as
/// malware, or could not be checked).
String scanProblemMessage(AppLocalizations l10n, ScanProblem problem) =>
    switch (problem) {
      ScanProblem.pending => l10n.fileScanPending,
      ScanProblem.infected => l10n.fileInfected,
      ScanProblem.failed => l10n.fileScanFailed,
    };

/// The scan problem [error] reports (the first coded detail naming one),
/// or null when it is about something else.
ScanProblem? scanProblemIn(Object? error) {
  if (error is! ApiException) {
    return null;
  }
  for (final Detail d in error.details) {
    final ScanProblem? p = scanProblemOf(d.code);
    if (p != null) {
      return p;
    }
  }
  return null;
}

/// What a file's [status] after uploading means for a post image: still
/// being scanned (`processing`, or `uploaded` before the scan starts),
/// blocked as malware (`quarantined`), refused (`rejected`), or usable.
/// The scan's own failure is not visible here: such a file stays
/// `processing` and posting answers `file_scan_failed`.
enum UploadedImageState {
  /// The malware scan is running.
  checking,

  /// Ready to attach.
  ready,

  /// Quarantined: malware was found.
  infected,

  /// Rejected or gone: it cannot be attached.
  unusable,
}

/// [UploadedImageState] of a file in [status].
UploadedImageState uploadedImageState(FileDtoStatus status) => switch (status) {
  // A state this app does not know: let the server decide on posting.
  FileDtoStatus.ready || FileDtoStatus.unrecognized => UploadedImageState.ready,
  FileDtoStatus.processing ||
  FileDtoStatus.uploaded ||
  FileDtoStatus.pendingUpload => UploadedImageState.checking,
  FileDtoStatus.quarantined => UploadedImageState.infected,
  FileDtoStatus.rejected ||
  FileDtoStatus.deleting ||
  FileDtoStatus.deleted => UploadedImageState.unusable,
};

/// How many images moderators withheld from the caller: `image_count`
/// above the images received (never negative).
int withheldImages(int imageCount, int received) =>
    imageCount > received ? imageCount - received : 0;

/// The answer was not an image the app can show.
class NotAnImage implements Exception {
  /// Creates the error.
  const NotAnImage();
}

/// Downloads community image [fileId]: a short-lived signed link
/// (`GET /files/{fileId}/access`, about five minutes) fetched right away.
/// When fetching fails because the link was refused (it expired or was
/// already used), a new link is asked for once before giving up. Links are
/// never stored or logged.
Future<Uint8List> loadCommunityImage(
  FileDownloader downloader,
  String fileId, {
  FileVariant? variant,
}) async {
  final Access first = await downloader.access(fileId, variant: variant);
  DownloadedFile file;
  try {
    file = await downloader.fetch(first);
  } on ApiException catch (error) {
    if (!_linkRefused(error)) {
      rethrow;
    }
    file = await downloader.fetch(
      await downloader.access(fileId, variant: variant),
    );
  }
  if (!file.isImage || file.bytes.isEmpty) {
    throw const NotAnImage();
  }
  return file.bytes;
}

/// A signed link the file server no longer accepts.
bool _linkRefused(ApiException error) =>
    error.kind == ApiErrorKind.server &&
    (error.statusCode == 401 ||
        error.statusCode == 403 ||
        error.statusCode == 404 ||
        error.statusCode == 410);

/// The bytes of a community image (post images and reported images), kept
/// for [communityImageCacheTime] after the last screen showing it goes
/// away. Invalidating it (a "try again" button) asks for a new signed
/// link.
final FutureProviderFamily<Uint8List, String> communityImageProvider =
    FutureProvider.autoDispose.family<Uint8List, String>((
      Ref ref,
      String fileId,
    ) {
      final KeepAliveLink link = ref.keepAlive();
      Timer? release;
      ref
        ..onCancel(() {
          release?.cancel();
          release = Timer(communityImageCacheTime, link.close);
        })
        ..onResume(() => release?.cancel())
        ..onDispose(() => release?.cancel());
      // Tiles and the full-screen viewer share the 1024 px preview variant
      // (the original while it is not rendered yet).
      return loadCommunityImage(
        ref.read(fileDownloaderProvider),
        fileId,
        variant: FileVariant.preview,
      );
    });
