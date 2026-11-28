import 'dart:typed_data';

import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/files/file_export.dart';
import 'package:montra_mobile/core/files/file_policy.dart';
import 'package:montra_mobile/core/files/file_source.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/features/communities/application/community_media.dart';
import 'package:montra_mobile/features/communities/presentation/community_images.dart';
import 'package:montra_mobile/features/communities/presentation/post_image_editor.dart';

import '../../helpers/communities_fakes.dart';
import '../../helpers/files_fakes.dart';

/// Pure helpers of community images (STOR-010) and the composer's image
/// controller: uploads, scan states, order, alt text and server answers.
void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  final AppLocalizations en = lookupAppLocalizations(const Locale('en'));
  final AppLocalizations hi = lookupAppLocalizations(const Locale('hi'));

  ApiException conflict(String code, String fileId) => ApiException(
    kind: ApiErrorKind.server,
    code: ErrorObjectCode.conflict,
    statusCode: 409,
    details: <Detail>[
      Detail(
        code: code,
        message: 'm',
        params: <String, String>{'file_id': fileId},
      ),
    ],
  );

  setUpAll(() {
    registerCommunityFallbacks();
    registerFileFallbacks();
    registerFallbackValue(access());
  });

  group('helpers', () {
    test('scan codes map to problems; only pending can be waited out', () {
      expect(scanProblemOf('file_scan_pending'), ScanProblem.pending);
      expect(scanProblemOf('file_infected'), ScanProblem.infected);
      expect(scanProblemOf('file_scan_failed'), ScanProblem.failed);
      expect(scanProblemOf('media_in_use'), isNull);
      expect(scanProblemOf(null), isNull);
      expect(ScanProblem.pending.mustRemove, isFalse);
      expect(ScanProblem.infected.mustRemove, isTrue);
      expect(ScanProblem.failed.mustRemove, isTrue);
      expect(
        scanProblemIn(conflict('file_infected', 'f')),
        ScanProblem.infected,
      );
      expect(scanProblemIn(conflict('media_in_use', 'f')), isNull);
      expect(scanProblemIn(Exception('x')), isNull);
    });

    test('scan problems are explained in English and Hindi', () {
      expect(
        scanProblemMessage(en, ScanProblem.pending),
        "We're still checking this file for malware. Try again in a moment.",
      );
      expect(scanProblemMessage(en, ScanProblem.infected), contains('malware'));
      expect(scanProblemMessage(en, ScanProblem.failed), contains('again'));
      for (final ScanProblem p in ScanProblem.values) {
        expect(scanProblemMessage(hi, p), isNot(scanProblemMessage(en, p)));
        // The same text through the shared error mapping (any 409 or
        // GET /files/{id}/access answer).
        expect(
          describeError(en, conflict(p.code, 'f')),
          scanProblemMessage(en, p),
        );
      }
    });

    test('a photo that still records its location is explained', () {
      const ApiException located = ApiException(
        kind: ApiErrorKind.server,
        code: ErrorObjectCode.unsupportedMediaType,
        statusCode: 422,
        details: <Detail>[Detail(code: 'location_metadata', message: 'm')],
      );
      expect(describeError(en, located), en.fileLocationMetadata);
      expect(
        describeError(
          en,
          const ApiException(
            kind: ApiErrorKind.server,
            code: ErrorObjectCode.unsupportedMediaType,
            statusCode: 422,
          ),
        ),
        en.errorUnsupportedFile,
      );
    });

    test('file states after uploading', () {
      expect(uploadedImageState(FileDtoStatus.ready), UploadedImageState.ready);
      expect(
        uploadedImageState(FileDtoStatus.processing),
        UploadedImageState.checking,
      );
      expect(
        uploadedImageState(FileDtoStatus.uploaded),
        UploadedImageState.checking,
      );
      expect(
        uploadedImageState(FileDtoStatus.quarantined),
        UploadedImageState.infected,
      );
      expect(
        uploadedImageState(FileDtoStatus.rejected),
        UploadedImageState.unusable,
      );
      expect(
        uploadedImageState(FileDtoStatus.unrecognized),
        UploadedImageState.ready,
      );
    });

    test('withheld images, aspect ratios, order and labels', () {
      expect(withheldImages(3, 1), 2);
      expect(withheldImages(1, 1), 0);
      expect(withheldImages(0, 2), 0);
      expect(aspectOf(1600, 1200), closeTo(4 / 3, 1e-9));
      expect(aspectOf(null, 1200), isNull);
      expect(aspectOf(0, 1200), isNull);
      final List<GalleryImage> g = galleryOfPost(<CommunityPostImageDto>[
        CommunityPostImageDto.fromJson(postImageJson('b', 1, alt: 'Receipt')),
        CommunityPostImageDto.fromJson(postImageJson('a', 0)),
      ]);
      expect(g.map((GalleryImage i) => i.fileId), <String>['a', 'b']);
      expect(g.first.aspect, closeTo(4 / 3, 1e-9));
      expect(imageLabel(en, g[0], 0, 2), 'Image 1 of 2');
      expect(imageLabel(en, g[1], 1, 2), 'Receipt');
      expect(imageLabel(hi, g[0], 0, 2), 'चित्र 1 / 2');
      final List<GalleryImage> r = galleryOfReport(<ModerationReportImageDto>[
        ModerationReportImageDto.fromJson(<String, Object?>{
          'file_id': 'y',
          'position': 1,
        }),
        ModerationReportImageDto.fromJson(<String, Object?>{
          'file_id': 'x',
          'position': 0,
          'alt_text': 'Bill',
        }),
      ]);
      expect(r.map((GalleryImage i) => i.fileId), <String>['x', 'y']);
      expect(r.first.altText, 'Bill');
    });
  });

  group('loadCommunityImage', () {
    late MockFileDownloader downloader;
    final DownloadedFile png = DownloadedFile(
      name: 'p.png',
      bytes: Uint8List.fromList(<int>[1, 2, 3]),
      mimeType: 'image/png',
    );

    setUp(() => downloader = MockFileDownloader());

    test('asks for a new signed link once when the first is refused', () async {
      int fetches = 0;
      when(() => downloader.access('f1')).thenAnswer((_) async => access());
      when(() => downloader.fetch(any())).thenAnswer((_) async {
        fetches++;
        if (fetches == 1) {
          throw const ApiException(
            kind: ApiErrorKind.server,
            code: ErrorObjectCode.forbidden,
            statusCode: 403,
          );
        }
        return png;
      });
      expect(await loadCommunityImage(downloader, 'f1'), png.bytes);
      verify(() => downloader.access('f1')).called(2);
    });

    test('other failures and non-images are errors', () async {
      when(() => downloader.access('f1')).thenAnswer((_) async => access());
      when(() => downloader.fetch(any()))
          .thenThrow(const ApiException(kind: ApiErrorKind.network));
      await expectLater(
        loadCommunityImage(downloader, 'f1'),
        throwsA(isA<ApiException>()),
      );
      verify(() => downloader.access('f1')).called(1);
      when(() => downloader.fetch(any()))
          .thenAnswer((_) async => downloadedFile());
      await expectLater(
        loadCommunityImage(downloader, 'f1'),
        throwsA(isA<NotAnImage>()),
      );
    });

    test('a scan answer from /access is passed on', () async {
      when(() => downloader.access('f1'))
          .thenThrow(conflict('file_scan_pending', 'f1'));
      await expectLater(
        loadCommunityImage(downloader, 'f1'),
        throwsA(
          predicate<Object>(
            (Object e) => scanProblemIn(e) == ScanProblem.pending,
          ),
        ),
      );
    });
  });

  group('PostImagesController', () {
    late MockFileUploader uploader;
    late MockCommunitiesApi api;
    late List<String> deleted;
    int uploads = 0;

    void stubUpload(Future<FileDto> Function(PickedFile file) answer) {
      when(
        () => uploader.upload(
          any(),
          any(),
          onStage: any(named: 'onStage'),
          onProgress: any(named: 'onProgress'),
          cancelToken: any(named: 'cancelToken'),
        ),
      ).thenAnswer((Invocation i) {
        uploads++;
        return answer(i.positionalArguments.first as PickedFile);
      });
    }

    setUp(() {
      uploader = MockFileUploader();
      api = MockCommunitiesApi();
      deleted = <String>[];
      uploads = 0;
      when(() => api.deleteUpload(any())).thenAnswer((Invocation i) async {
        deleted.add(i.positionalArguments.first as String);
      });
      stubUpload((PickedFile f) async => mediaFile(id: 'f-${f.name}'));
    });

    PostImagesController controller({
      List<CommunityPostImageDto> initial = const <CommunityPostImageDto>[],
    }) => PostImagesController(uploader: uploader, api: api, initial: initial);

    test('adds up to four, uploads each as community media, and sends them '
        'in order with their alt text', () async {
      final PostImagesController c = controller();
      final int left = c.add(<PickedFile>[
        for (int i = 1; i <= 5; i++) pickedFile(name: '$i.jpg'),
      ]);
      expect(left, 1);
      expect(c.images, hasLength(maxPostImages));
      expect(c.room, 0);
      expect(c.uploading, isTrue);
      await pumpEventQueue();
      expect(c.uploading, isFalse);
      verify(
        () => uploader.upload(
          any(),
          UploadPurpose.communityMedia,
          onStage: any(named: 'onStage'),
          onProgress: any(named: 'onProgress'),
          cancelToken: any(named: 'cancelToken'),
        ),
      ).called(4);
      c
        ..move(2, 0)
        ..move(9, 0); // ignored
      c.images.first.alt.text = '  My grocery list  ';
      c.remove(c.images.last);
      expect(deleted, <String>['f-4.jpg']);
      expect(
        c.inputs.map((CommunityPostImageInput i) => i.toJson()).toList(),
        <Object?>[
          <String, Object?>{
            'alt_text': 'My grocery list',
            'file_id': 'f-3.jpg',
          },
          <String, Object?>{'file_id': 'f-1.jpg'},
          <String, Object?>{'file_id': 'f-2.jpg'},
        ],
      );
      // Leaving without posting deletes what was uploaded here.
      c.dispose();
      await pumpEventQueue();
      expect(deleted, <String>['f-4.jpg', 'f-3.jpg', 'f-1.jpg', 'f-2.jpg']);
    });

    test('posted images are kept when the composer closes', () async {
      final PostImagesController c = controller()
        ..add(<PickedFile>[pickedFile()]);
      await pumpEventQueue();
      c
        ..markPosted()
        ..dispose();
      await pumpEventQueue();
      expect(deleted, isEmpty);
    });

    test('editing: existing images are in order, unchanged until edited, '
        'and never deleted from here', () async {
      final PostImagesController c = controller(
        initial: <CommunityPostImageDto>[
          CommunityPostImageDto.fromJson(postImageJson('b', 1)),
          CommunityPostImageDto.fromJson(postImageJson('a', 0, alt: 'A')),
        ],
      );
      expect(c.images.map((ComposerImage i) => i.fileId), <String>['a', 'b']);
      expect(c.images.first.state, ComposerImageState.ready);
      expect(c.changed, isFalse);
      c.images.first.alt.text = 'A ';
      expect(c.changed, isFalse);
      c.move(0, 1);
      expect(c.changed, isTrue);
      c.remove(c.images.first);
      await pumpEventQueue();
      expect(deleted, isEmpty);
      expect(
        c.inputs.map((CommunityPostImageInput i) => i.toJson()).toList(),
        <Object?>[
          <String, Object?>{'alt_text': 'A', 'file_id': 'a'},
        ],
      );
      c.dispose();
    });

    test('a failed upload can be tried again; a photo with its location '
        'cannot', () async {
      stubUpload((PickedFile f) async {
        if (uploads == 1) {
          throw const ApiException(kind: ApiErrorKind.network);
        }
        if (f.name == 'gps.jpg') {
          throw const ApiException(
            kind: ApiErrorKind.server,
            code: ErrorObjectCode.unsupportedMediaType,
            statusCode: 422,
            details: <Detail>[Detail(code: 'location_metadata', message: 'm')],
          );
        }
        return mediaFile(id: 'f-${f.name}');
      });
      final PostImagesController c = controller()
        ..add(<PickedFile>[pickedFile(name: 'a.jpg')]);
      await pumpEventQueue();
      final ComposerImage a = c.images.single;
      expect(a.state, ComposerImageState.failed);
      expect(a.canRetry, isTrue);
      expect(c.hasFailed, isTrue);
      c.retry(a);
      await pumpEventQueue();
      expect(a.state, ComposerImageState.ready);
      expect(a.fileId, 'f-a.jpg');
      c.add(<PickedFile>[pickedFile(name: 'gps.jpg')]);
      await pumpEventQueue();
      final ComposerImage gps = c.images.last;
      expect(gps.state, ComposerImageState.failed);
      expect(gps.canRetry, isFalse);
      expect(describeError(en, gps.uploadError!), en.fileLocationMetadata);
      c.dispose();
    });

    testWidgets('waits for the malware scan: processing, then ready', (
      WidgetTester tester,
    ) async {
      stubUpload(
        (PickedFile f) async => mediaFile(id: 'f1', status: 'processing'),
      );
      int polls = 0;
      when(() => api.uploadStatus('f1')).thenAnswer((_) async {
        polls++;
        return mediaFile(id: 'f1', status: polls < 2 ? 'processing' : 'ready');
      });
      final PostImagesController c = controller()
        ..add(<PickedFile>[pickedFile()]);
      await tester.pump();
      expect(c.images.single.state, ComposerImageState.checking);
      expect(c.uploading, isTrue);
      await tester.pump(const Duration(seconds: 2));
      expect(c.images.single.state, ComposerImageState.checking);
      await tester.pump(const Duration(seconds: 2));
      expect(c.images.single.state, ComposerImageState.ready);
      expect(c.uploading, isFalse);
      expect(polls, 2);
      c.dispose();
    });

    testWidgets('a quarantined upload is blocked and cannot be retried', (
      WidgetTester tester,
    ) async {
      stubUpload(
        (PickedFile f) async => mediaFile(id: 'f1', status: 'processing'),
      );
      when(() => api.uploadStatus('f1'))
          .thenAnswer((_) async => mediaFile(id: 'f1', status: 'quarantined'));
      final PostImagesController c = controller()
        ..add(<PickedFile>[pickedFile()]);
      await tester.pump();
      await tester.pump(const Duration(seconds: 3));
      final ComposerImage i = c.images.single;
      expect(i.state, ComposerImageState.failed);
      expect(i.scanProblem, ScanProblem.infected);
      expect(i.canRetry, isFalse);
      c.remove(i);
      expect(deleted, <String>['f1']);
      c.dispose();
    });

    testWidgets('a scan that does not finish lets the server answer after '
        'the wait; closing the composer stops polling', (
      WidgetTester tester,
    ) async {
      stubUpload(
        (PickedFile f) async => mediaFile(id: 'f1', status: 'processing'),
      );
      int polls = 0;
      when(() => api.uploadStatus('f1')).thenAnswer((_) async {
        polls++;
        return mediaFile(id: 'f1', status: 'processing');
      });
      final PostImagesController c = controller()
        ..add(<PickedFile>[pickedFile()]);
      for (int s = 0; s < 62; s++) {
        await tester.pump(const Duration(seconds: 1));
      }
      expect(c.images.single.state, ComposerImageState.ready);
      final int seen = polls;
      await tester.pump(const Duration(seconds: 10));
      expect(polls, seen);

      final PostImagesController d = controller()
        ..add(<PickedFile>[pickedFile()]);
      await tester.pump();
      await tester.pump(const Duration(seconds: 3));
      final int before = polls;
      expect(before, greaterThan(seen));
      d.dispose();
      await tester.pump(const Duration(seconds: 10));
      expect(polls, before);
      c.dispose();
      // testWidgets fails when a timer is still pending here.
    });

    test('server answers land on the images they are about', () async {
      final PostImagesController c = controller()
        ..add(<PickedFile>[
          pickedFile(name: '1.jpg'),
          pickedFile(name: '2.jpg'),
          pickedFile(name: '3.jpg'),
        ]);
      await pumpEventQueue();
      final bool any = c.applyServerErrors(
        en,
        const ApiException(
          kind: ApiErrorKind.server,
          code: ErrorObjectCode.validationError,
          statusCode: 422,
          details: <Detail>[
            Detail(
              field: 'body.images',
              code: 'too_many',
              message: 'm',
              params: <String, String>{'max': '4'},
            ),
            Detail(
              field: 'body.images[1].alt_text',
              code: 'too_long',
              message: 'm',
              params: <String, String>{'max': '300'},
            ),
            Detail(
              field: 'body.images[2].file_id',
              code: 'duplicate_image',
              message: 'm',
            ),
          ],
        ),
      );
      expect(any, isTrue);
      expect(c.sectionError, 'Add up to 4 images.');
      expect(c.images[1].altError, en.fieldTooLong('300'));
      expect(c.images[2].fileError, en.communityErrorDuplicateImage);
      c.clearErrors();
      expect(c.sectionError, isNull);
      expect(c.images[1].altError, isNull);

      // Scan answers name the file: pending is a note, the others block.
      c.applyServerErrors(en, conflict('file_scan_pending', 'f-1.jpg'));
      expect(c.images[0].fileError, en.fileScanPending);
      expect(c.images[0].state, ComposerImageState.ready);
      c.applyServerErrors(en, conflict('file_scan_failed', 'f-2.jpg'));
      expect(c.images[1].state, ComposerImageState.failed);
      expect(c.images[1].scanProblem, ScanProblem.failed);
      expect(c.images[1].canRetry, isTrue);
      c.applyServerErrors(en, conflict('file_infected', 'f-3.jpg'));
      expect(c.images[2].scanProblem, ScanProblem.infected);
      expect(c.images[2].canRetry, isFalse);
      expect(c.hasFailed, isTrue);
      // Uploading the unchecked one again replaces its file.
      c.retry(c.images[1]);
      await pumpEventQueue();
      expect(deleted, contains('f-2.jpg'));
      expect(c.images[1].state, ComposerImageState.ready);
      expect(c.images[1].scanProblem, isNull);
      expect(
        c.applyServerErrors(en, conflict('media_in_use', 'unrelated')),
        isFalse,
      );
      c.dispose();
    });
  });
}

/// An uploaded `community_media` file in [status].
FileDto mediaFile({String id = 'f1', String status = 'ready'}) =>
    FileDto.fromJson(<String, Object?>{
      ...fileDtoJson(id: id, purpose: 'community_media', name: 'photo.jpg'),
      'status': status,
    });
