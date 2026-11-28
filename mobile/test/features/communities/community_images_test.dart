import 'dart:async';
import 'dart:convert';
import 'dart:typed_data';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/files/file_export.dart';
import 'package:montra_mobile/core/files/file_policy.dart';
import 'package:montra_mobile/core/files/file_source.dart';
import 'package:montra_mobile/core/files/file_uploader.dart';
import 'package:montra_mobile/features/communities/data/communities_api.dart';
import 'package:montra_mobile/features/communities/presentation/community_images.dart';
import 'package:montra_mobile/features/moderation/data/moderation_api.dart';

import '../../helpers/communities_fakes.dart';
import '../../helpers/files_fakes.dart';
import '../../helpers/moderation_fakes.dart';
import '../../helpers/router_app.dart';

/// A 1×1 PNG.
final Uint8List png = base64Decode(
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA'
  '60e6kgAAAABJRU5ErkJggg==',
);

/// A picked photo named [name].
PickedFile photo(String name) =>
    PickedFile(name: name, bytes: png, mimeType: 'image/png');

/// An uploaded `community_media` file.
FileDto mediaFile(String id, {String status = 'ready'}) =>
    FileDto.fromJson(<String, Object?>{
      ...fileDtoJson(id: id, purpose: 'community_media', name: 'photo.png'),
      'status': status,
    });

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

const ApiException locationKept = ApiException(
  kind: ApiErrorKind.server,
  code: ErrorObjectCode.unsupportedMediaType,
  statusCode: 422,
  details: <Detail>[Detail(code: 'location_metadata', message: 'm')],
);

/// Images on community posts (STOR-010): the composer (pick, upload,
/// reorder, describe, remove, server answers), edits, feed and post
/// galleries, withheld images, the full-screen viewer and reported images.
void main() {
  late MockCommunitiesApi api;
  late MockModerationApi moderation;
  late MockFileUploader uploader;
  late MockFileDownloader downloader;
  late FakeFileSource source;
  late List<String> deleted;
  late Map<String, Completer<FileDto>> uploads;

  setUpAll(() {
    registerCommunityFallbacks();
    registerModerationFallbacks();
    registerFileFallbacks();
    registerFallbackValue(access());
  });

  setUp(() {
    api = MockCommunitiesApi();
    moderation = MockModerationApi();
    uploader = MockFileUploader();
    downloader = MockFileDownloader();
    source = FakeFileSource();
    final List<String> deletedHere = deleted = <String>[];
    uploads = <String, Completer<FileDto>>{};
    when(() => api.deleteUpload(any())).thenAnswer((Invocation i) async {
      deletedHere.add(i.positionalArguments.first as String);
    });
    // Uploads finish when the test completes them (or right away when no
    // completer was registered for that file name).
    when(
      () => uploader.upload(
        any(),
        any(),
        onStage: any(named: 'onStage'),
        onProgress: any(named: 'onProgress'),
        cancelToken: any(named: 'cancelToken'),
      ),
    ).thenAnswer((Invocation i) {
      final PickedFile f = i.positionalArguments.first as PickedFile;
      final Completer<FileDto>? waiting = uploads[f.name];
      return waiting?.future ?? Future<FileDto>.value(mediaFile('f-${f.name}'));
    });
    when(() => downloader.access(any(), variant: any(named: 'variant')))
        .thenAnswer((Invocation i) async => access(filename: 'p.png'));
    when(() => downloader.fetch(any())).thenAnswer(
      (_) async =>
          DownloadedFile(name: 'p.png', bytes: png, mimeType: 'image/png'),
    );
  });

  List<Override> overrides() => <Override>[
    communitiesApiProvider.overrideWithValue(api),
    moderationApiProvider.overrideWithValue(moderation),
    fileUploaderProvider.overrideWithValue(uploader),
    fileDownloaderProvider.overrideWithValue(downloader),
    fileSourceProvider.overrideWithValue(source),
  ];

  Future<GoRouter> pump(WidgetTester tester, String location) async {
    tester.view.physicalSize = const Size(1080, 2340);
    tester.view.devicePixelRatio = 3;
    addTearDown(tester.view.reset);
    final ({Widget app, GoRouter router}) r = routedApp(
      location,
      overrides: overrides(),
    );
    await tester.pumpWidget(r.app);
    await tester.pumpAndSettle();
    return r.router;
  }

  Future<void> scrollTo(WidgetTester tester, Finder finder) async {
    await tester.scrollUntilVisible(
      finder,
      200,
      scrollable: find.byType(Scrollable).first,
    );
    await tester.pumpAndSettle();
  }

  /// Picks [files] from the photo library. With [settle] false, frames
  /// are pumped for a second instead (an upload or scan still running
  /// animates its progress bar).
  Future<void> pickPhotos(
    WidgetTester tester,
    List<PickedFile> files, {
    bool settle = true,
  }) async {
    source.enqueue(files);
    final Finder add = find.widgetWithText(OutlinedButton, 'Add images');
    await scrollTo(tester, add);
    await tester.tap(add);
    await tester.pumpAndSettle();
    await tester.tap(find.text('Choose a photo'));
    if (settle) {
      await tester.pumpAndSettle();
    } else {
      for (int i = 0; i < 10; i++) {
        await tester.pump(const Duration(milliseconds: 100));
      }
    }
  }

  /// Scrolls to the [label] button and taps it (snack bars, which can
  /// cover the end of the form, are dismissed first).
  Future<void> tapButton(WidgetTester tester, String label) async {
    final Finder button = find.widgetWithText(FilledButton, label);
    await scrollTo(tester, button);
    tester
        .state<ScaffoldMessengerState>(find.byType(ScaffoldMessenger))
        .clearSnackBars();
    await tester.pumpAndSettle();
    await tester.tap(button);
    await tester.pumpAndSettle();
  }

  FilledButton publishButton(WidgetTester tester) =>
      tester.widget<FilledButton>(find.widgetWithText(FilledButton, 'Publish'));

  List<CommunityPostInput> stubCreate() {
    final List<CommunityPostInput> sent = <CommunityPostInput>[];
    when(() => api.createPost('com-1', any())).thenAnswer((Invocation i) async {
      sent.add(i.positionalArguments[1] as CommunityPostInput);
      return post(id: 'post-new');
    });
    when(() => api.post('post-new')).thenAnswer((_) async => postDetail());
    return sent;
  }

  group('composer', () {
    testWidgets('picks up to four photos, waits for the uploads, reorders, '
        'removes, describes and sends them in order', (
      WidgetTester tester,
    ) async {
      stubCommunity(api);
      final List<CommunityPostInput> sent = stubCreate();
      uploads['1.png'] = Completer<FileDto>();
      final GoRouter router = await pump(
        tester,
        '/communities/com-1/posts/new',
      );
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Title'),
        'My budget board',
      );
      await pickPhotos(tester, <PickedFile>[
        photo('1.png'),
        photo('2.png'),
        photo('3.png'),
      ], settle: false);
      expect(source.manyRequests.single.$2, UploadPurpose.communityMedia);
      expect(source.manyRequests.single.$3, 4);
      expect(find.text('Image 1 of 3'), findsOneWidget);
      expect(find.text('Uploaded'), findsNWidgets(2));
      // Posting waits for the upload still running.
      await tester.scrollUntilVisible(
        find.widgetWithText(FilledButton, 'Publish'),
        200,
        scrollable: find.byType(Scrollable).first,
      );
      await tester.pump();
      expect(
        find.text('Posting is available once the images finish uploading.'),
        findsOneWidget,
      );
      expect(publishButton(tester).onPressed, isNull);
      uploads['1.png']!.complete(mediaFile('f-1.png'));
      await tester.pumpAndSettle();
      expect(publishButton(tester).onPressed, isNotNull);

      // Only one more fits.
      await pickPhotos(tester, <PickedFile>[photo('4.png'), photo('5.png')]);
      expect(source.manyRequests.last.$3, 1);
      expect(find.text('Image 4 of 4'), findsOneWidget);
      await scrollTo(tester, find.textContaining("You've added 4 images"));
      expect(
        tester
            .widget<OutlinedButton>(
              find.widgetWithText(OutlinedButton, 'Add images'),
            )
            .onPressed,
        isNull,
      );

      // Move image 3 up, remove the last, describe the first.
      await scrollTo(tester, find.byTooltip('Move image 3 up'));
      await tester.tap(find.byTooltip('Move image 3 up'));
      await tester.pumpAndSettle();
      await scrollTo(tester, find.byTooltip('Remove image 4'));
      await tester.tap(find.byTooltip('Remove image 4'));
      await tester.pumpAndSettle();
      expect(deleted, <String>['f-4.png']);
      expect(find.text('Image 4 of 4'), findsNothing);
      await tester.scrollUntilVisible(
        find.widgetWithText(TextField, 'Description of image 1 (alt text)'),
        -200,
        scrollable: find.byType(Scrollable).first,
      );
      expect(
        find.text(
          'No description yet. Adding one helps people who use screen '
          'readers.',
        ),
        findsNWidgets(3),
      );
      await tester.enterText(
        find.widgetWithText(TextField, 'Description of image 1 (alt text)'),
        'A whiteboard with my monthly budget',
      );
      await tester.pumpAndSettle();
      await tapButton(tester, 'Publish');
      expect(sent.single.toJson()['images'], <Object?>[
        <String, Object?>{
          'alt_text': 'A whiteboard with my monthly budget',
          'file_id': 'f-1.png',
        },
        <String, Object?>{'file_id': 'f-3.png'},
        <String, Object?>{'file_id': 'f-2.png'},
      ]);
      expect(router.state.uri.toString(), '/posts/post-new');
      // Posted images are not deleted when the composer closes.
      expect(deleted, <String>['f-4.png']);
    });

    testWidgets('a photo that keeps its location is explained and cannot be '
        'retried; a failed upload can', (WidgetTester tester) async {
      stubCommunity(api);
      final List<CommunityPostInput> sent = stubCreate();
      int attempts = 0;
      when(
        () => uploader.upload(
          any(),
          any(),
          onStage: any(named: 'onStage'),
          onProgress: any(named: 'onProgress'),
          cancelToken: any(named: 'cancelToken'),
        ),
      ).thenAnswer((Invocation i) async {
        final PickedFile f = i.positionalArguments.first as PickedFile;
        if (f.name == 'gps.png') {
          throw locationKept;
        }
        if (attempts++ == 0) {
          throw const ApiException(kind: ApiErrorKind.network);
        }
        return mediaFile('f-ok');
      });
      await pump(tester, '/communities/com-1/posts/new');
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Title'),
        'Photos',
      );
      await pickPhotos(tester, <PickedFile>[photo('gps.png'), photo('ok.png')]);
      expect(find.textContaining('still records where it was taken'), findsOne);
      expect(find.text("You're offline"), findsNothing);
      // Only the offline one offers "try again".
      expect(find.text('Try again'), findsOneWidget);
      expect(find.bySemanticsLabel('Upload image 2 again'), findsOneWidget);

      await tapButton(tester, 'Publish');
      expect(sent, isEmpty);
      expect(
        find.text(
          "Some images didn't upload. Try them again or remove them before "
          'posting.',
        ),
        findsWidgets,
      );

      await scrollTo(tester, find.text('Try again'));
      await tester.tap(find.text('Try again'));
      await tester.pumpAndSettle();
      expect(find.text('Uploaded'), findsOneWidget);
      await scrollTo(tester, find.byTooltip('Remove image 1'));
      await tester.tap(find.byTooltip('Remove image 1'));
      await tester.pumpAndSettle();
      await tapButton(tester, 'Publish');
      expect(sent.single.toJson()['images'], <Object?>[
        <String, Object?>{'file_id': 'f-ok'},
      ]);
    });

    testWidgets('malware scan answers are shown on the image they are about', (
      WidgetTester tester,
    ) async {
      stubCommunity(api);
      final List<ApiException> answers = <ApiException>[
        conflict('file_scan_pending', 'f-a.png'),
        conflict('file_scan_failed', 'f-a.png'),
        conflict('file_infected', 'f-b.png'),
      ];
      when(() => api.createPost('com-1', any())).thenAnswer((_) async {
        throw answers.removeAt(0);
      });
      await pump(tester, '/communities/com-1/posts/new');
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Title'),
        'Scanned',
      );
      await pickPhotos(tester, <PickedFile>[photo('a.png'), photo('b.png')]);
      Future<void> publish() async {
        await tapButton(tester, 'Publish');
      }

      await publish();
      await tester.scrollUntilVisible(
        find.text('Image 1 of 2'),
        -200,
        scrollable: find.byType(Scrollable).first,
      );
      expect(
        find.text(
          "We're still checking this file for malware. Try again in a moment.",
        ),
        findsWidgets,
      );
      await publish();
      expect(
        find.text(
          "We couldn't check this file for malware. Remove it and upload it "
          'again.',
        ),
        findsWidgets,
      );
      // It can be uploaded again.
      expect(find.bySemanticsLabel('Upload image 1 again'), findsOneWidget);
      await scrollTo(tester, find.text('Try again'));
      await tester.tap(find.text('Try again'));
      await tester.pumpAndSettle();
      expect(deleted, <String>['f-a.png']);
      await publish();
      expect(
        find.text(
          'This file was blocked because it contains malware. Remove it and '
          'upload a different one.',
        ),
        findsWidgets,
      );
      expect(find.text('Try again'), findsNothing);
      verify(() => api.createPost('com-1', any())).called(3);
      // Posting again is refused until the blocked image is removed.
      await publish();
      verifyNever(() => api.createPost('com-1', any()));
    });

    testWidgets('an upload being scanned shows "Checking for malware" and '
        'posting waits for it', (WidgetTester tester) async {
      stubCommunity(api);
      final List<CommunityPostInput> sent = stubCreate();
      uploads['s.png'] = Completer<FileDto>()
        ..complete(mediaFile('f-s', status: 'processing'));
      bool scanned = false;
      when(() => api.uploadStatus('f-s')).thenAnswer(
        (_) async => mediaFile('f-s', status: scanned ? 'ready' : 'processing'),
      );
      await pump(tester, '/communities/com-1/posts/new');
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Title'),
        'Scanning',
      );
      await pickPhotos(tester, <PickedFile>[photo('s.png')], settle: false);
      expect(find.text('Checking for malware…'), findsOneWidget);
      await tester.scrollUntilVisible(
        find.widgetWithText(FilledButton, 'Publish'),
        200,
        scrollable: find.byType(Scrollable).first,
      );
      await tester.pump(const Duration(seconds: 5));
      expect(find.text('Checking for malware…'), findsOneWidget);
      expect(publishButton(tester).onPressed, isNull);
      scanned = true;
      await tester.pump(const Duration(seconds: 2));
      await tester.pumpAndSettle();
      expect(find.text('Checking for malware…'), findsNothing);
      expect(publishButton(tester).onPressed, isNotNull);
      await tapButton(tester, 'Publish');
      expect(sent.single.toJson()['images'], <Object?>[
        <String, Object?>{'file_id': 'f-s'},
      ]);
    });

    testWidgets('server answers about images: too many and a duplicate', (
      WidgetTester tester,
    ) async {
      stubCommunity(api);
      when(() => api.createPost('com-1', any())).thenThrow(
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
              field: 'body.images[1].file_id',
              code: 'duplicate_image',
              message: 'm',
            ),
          ],
        ),
      );
      await pump(tester, '/communities/com-1/posts/new');
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Title'),
        'Twice',
      );
      await pickPhotos(tester, <PickedFile>[photo('a.png'), photo('b.png')]);
      await tapButton(tester, 'Publish');
      await tester.scrollUntilVisible(
        find.text('Add up to 4 images.'),
        -200,
        scrollable: find.byType(Scrollable).first,
      );
      expect(find.text('Add up to 4 images.'), findsOneWidget);
      await scrollTo(tester, find.text('Each image can be added once.'));
      expect(find.text('Each image can be added once.'), findsOneWidget);
    });

    testWidgets('editing keeps the images unless they change; a change sends '
        'the new list', (WidgetTester tester) async {
      stubCommunity(api);
      when(() => api.post('post-1')).thenAnswer(
        (_) async => postDetail(
          overrides: <String, Object?>{
            'mine': true,
            'images': <Object?>[
              postImageJson('img-a', 0, alt: 'Receipt'),
              postImageJson('img-b', 1),
            ],
            'image_count': 2,
          },
        ),
      );
      final List<CommunityPostInput> sent = <CommunityPostInput>[];
      when(() => api.updatePost('post-1', any()))
          .thenAnswer((Invocation i) async {
            sent.add(i.positionalArguments[1] as CommunityPostInput);
            return post();
          });
      final GoRouter router = await pump(tester, '/posts/post-1');
      unawaited(router.push<void>('/posts/post-1/edit'));
      await tester.pumpAndSettle();
      expect(find.text('Edit post'), findsOneWidget);
      await scrollTo(tester, find.text('Image 2 of 2'));
      expect(find.text('On the post'), findsNWidgets(2));
      await tapButton(tester, 'Save');
      expect(sent.single.toJson().containsKey('images'), isFalse);
    });

    testWidgets('editing: removing an image sends the rest; removing all '
        'sends an empty list', (WidgetTester tester) async {
      stubCommunity(api);
      when(() => api.post('post-1')).thenAnswer(
        (_) async => postDetail(
          overrides: <String, Object?>{
            'mine': true,
            'images': <Object?>[
              postImageJson('img-a', 0, alt: 'Receipt'),
              postImageJson('img-b', 1),
            ],
            'image_count': 2,
          },
        ),
      );
      final List<CommunityPostInput> sent = <CommunityPostInput>[];
      when(() => api.updatePost('post-1', any()))
          .thenAnswer((Invocation i) async {
            sent.add(i.positionalArguments[1] as CommunityPostInput);
            return post();
          });
      final GoRouter router = await pump(tester, '/posts/post-1');
      unawaited(router.push<void>('/posts/post-1/edit'));
      await tester.pumpAndSettle();
      await scrollTo(tester, find.byTooltip('Remove image 1'));
      await tester.tap(find.byTooltip('Remove image 1'));
      await tester.pumpAndSettle();
      await tapButton(tester, 'Save');
      expect(sent.single.toJson()['images'], <Object?>[
        <String, Object?>{'file_id': 'img-b'},
      ]);

      unawaited(router.push<void>('/posts/post-1/edit'));
      await tester.pumpAndSettle();
      for (int i = 0; i < 2; i++) {
        await scrollTo(tester, find.byTooltip('Remove image 1'));
        await tester.tap(find.byTooltip('Remove image 1'));
        await tester.pumpAndSettle();
      }
      await tapButton(tester, 'Save');
      expect(sent.last.toJson()['images'], <Object?>[]);
      // Images already on the post are deleted by the server, not here.
      expect(deleted, isEmpty);
    });
  });

  group('feed and post', () {
    testWidgets('a feed card shows the images with their alt text; tapping '
        'opens the viewer', (WidgetTester tester) async {
      final SemanticsHandle semantics = tester.ensureSemantics();
      stubCommunity(
        api,
        posts: <CommunityPostDto>[
          CommunityPostDto.fromJson(
            postJson(
              images: <Map<String, Object?>>[
                postImageJson('img-b', 1),
                postImageJson('img-a', 0, alt: 'Grocery receipt'),
                postImageJson('img-c', 2),
              ],
            ),
          ),
        ],
      );
      await pump(tester, '/communities/com-1');
      expect(find.byType(ImageGrid), findsOneWidget);
      expect(find.bySemanticsLabel(RegExp('^Grocery receipt')), findsOneWidget);
      expect(find.bySemanticsLabel(RegExp('^Image 2 of 3')), findsOneWidget);
      expect(find.bySemanticsLabel(RegExp('^Image 3 of 3')), findsOneWidget);
      verify(() => downloader.access('img-a', variant: FileVariant.preview))
          .called(1);

      await tester.ensureVisible(
        find.bySemanticsLabel(RegExp('^Image 2 of 3')),
      );
      await tester.pumpAndSettle();
      await tester.tap(find.bySemanticsLabel(RegExp('^Image 2 of 3')));
      await tester.pumpAndSettle();
      expect(find.byType(ImageViewerScreen), findsOneWidget);
      expect(find.text('Image 2 of 3'), findsOneWidget);
      expect(find.text("The author didn't describe this image."), findsOne);
      expect(find.byType(InteractiveViewer), findsWidgets);
      await tester.tap(find.byTooltip('Previous image'));
      await tester.pumpAndSettle();
      expect(find.text('Image 1 of 3'), findsOneWidget);
      expect(find.text('Grocery receipt'), findsOneWidget);
      await tester.tap(find.byTooltip('Next image'));
      await tester.pumpAndSettle();
      await tester.tap(find.byTooltip('Next image'));
      await tester.pumpAndSettle();
      expect(find.text('Image 3 of 3'), findsOneWidget);
      expect(
        tester
            .widget<IconButton>(
              find.widgetWithIcon(IconButton, Icons.chevron_right),
            )
            .onPressed,
        isNull,
      );
      await tester.tap(find.byTooltip('Close'));
      await tester.pumpAndSettle();
      expect(find.byType(ImageViewerScreen), findsNothing);
      semantics.dispose();
    });

    testWidgets('an image that fails to load offers to load it again with a '
        'new link', (WidgetTester tester) async {
      int asks = 0;
      when(() => downloader.access('img-a', variant: FileVariant.preview))
          .thenAnswer((_) async {
            asks++;
            if (asks == 1) {
              throw const ApiException(kind: ApiErrorKind.network);
            }
            return access(filename: 'p.png');
          });
      when(() => api.post('post-1')).thenAnswer(
        (_) async => postDetail(
          overrides: <String, Object?>{
            'images': <Object?>[postImageJson('img-a', 0)],
            'image_count': 1,
          },
        ),
      );
      stubCommunity(api);
      await pump(tester, '/posts/post-1');
      expect(find.byTooltip('Load image 1 again'), findsOneWidget);
      await tester.tap(find.byTooltip('Load image 1 again'));
      await tester.pumpAndSettle();
      expect(find.byTooltip('Load image 1 again'), findsNothing);
      expect(asks, 2);
    });

    testWidgets('a blocked or still-checking image says so', (
      WidgetTester tester,
    ) async {
      when(() => downloader.access('img-a', variant: FileVariant.preview))
          .thenThrow(conflict('file_infected', 'img-a'));
      when(() => downloader.access('img-b', variant: FileVariant.preview))
          .thenThrow(conflict('file_scan_pending', 'img-b'));
      when(() => api.post('post-1')).thenAnswer(
        (_) async => postDetail(
          overrides: <String, Object?>{
            'images': <Object?>[
              postImageJson('img-a', 0),
              postImageJson('img-b', 1),
            ],
            'image_count': 2,
          },
        ),
      );
      stubCommunity(api);
      await pump(tester, '/posts/post-1');
      expect(
        find.byTooltip(
          'This file was blocked because it contains malware. Remove it and '
          'upload a different one.',
        ),
        findsOneWidget,
      );
      expect(
        find.byTooltip(
          "Load image 2 again. We're still checking this file for malware. "
          'Try again in a moment.',
        ),
        findsOneWidget,
      );
    });

    testWidgets('images withheld by moderators are counted, not shown', (
      WidgetTester tester,
    ) async {
      stubCommunity(
        api,
        posts: <CommunityPostDto>[
          CommunityPostDto.fromJson(
            postJson(status: 'hidden', imageCount: 2, title: 'Hidden one'),
          ),
          CommunityPostDto.fromJson(
            postJson(
              id: 'post-2',
              status: 'removed',
              mine: true,
              imageCount: 1,
              title: 'Removed one',
            ),
          ),
        ],
      );
      await pump(tester, '/communities/com-1');
      expect(find.text('2 images are hidden by moderators.'), findsOneWidget);
      await scrollTo(tester, find.text('1 image was removed by moderators.'));
      expect(find.text('1 image was removed by moderators.'), findsOneWidget);
      expect(find.byType(ImageGrid), findsNothing);
      verifyNever(
        () => downloader.access(any(), variant: any(named: 'variant')),
      );
    });

    testWidgets('moderators see the images of hidden and removed posts, '
        'labelled', (WidgetTester tester) async {
      stubCommunity(
        api,
        value: community(myRole: 'moderator', canModerate: true),
        posts: <CommunityPostDto>[
          CommunityPostDto.fromJson(
            postJson(
              status: 'hidden',
              images: <Map<String, Object?>>[postImageJson('img-a', 0)],
            ),
          ),
          CommunityPostDto.fromJson(
            postJson(
              id: 'post-2',
              status: 'removed',
              images: <Map<String, Object?>>[
                postImageJson('img-b', 0, width: 900, height: 1600),
              ],
            ),
          ),
        ],
      );
      await pump(tester, '/communities/com-1');
      expect(
        find.text(
          'Hidden by a moderator: only the author and moderators see these '
          'images',
        ),
        findsOneWidget,
      );
      await scrollTo(
        tester,
        find.text('Removed by a moderator: only moderators see these images'),
      );
      expect(find.byType(ImageGrid), findsWidgets);
    });

    testWidgets('the post page shows a four-image grid', (
      WidgetTester tester,
    ) async {
      stubCommunity(api);
      when(() => api.post('post-1')).thenAnswer(
        (_) async => postDetail(
          overrides: <String, Object?>{
            'images': <Object?>[
              for (int i = 0; i < 4; i++) postImageJson('img-$i', i),
            ],
            'image_count': 4,
          },
        ),
      );
      await pump(tester, '/posts/post-1');
      expect(find.byType(ImageTile), findsNWidgets(4));
      for (int i = 0; i < 4; i++) {
        verify(() => downloader.access('img-$i', variant: FileVariant.preview))
            .called(1);
      }
      // Each image is a 48dp+ target.
      for (final Element e in find.byType(ImageTile).evaluate()) {
        final Size size = e.size!;
        expect(size.width, greaterThanOrEqualTo(48));
        expect(size.height, greaterThanOrEqualTo(48));
      }
    });
  });

  testWidgets('the report queue shows the reported post\'s images', (
    WidgetTester tester,
  ) async {
    when(() => api.get('com-1')).thenAnswer(
      (_) async => community(myRole: 'moderator', canModerate: true),
    );
    when(() => api.moderationReports('com-1', status: 'open')).thenAnswer(
      (_) async => <ModerationReportDto>[
        ModerationReportDto.fromJson(<String, Object?>{
          ...report(targetType: 'post').toJson(),
          'images': <Object?>[
            <String, Object?>{'file_id': 'r-2', 'position': 1},
            <String, Object?>{
              'file_id': 'r-1',
              'position': 0,
              'alt_text': 'Screenshot of a loan offer',
            },
          ],
        }),
      ],
    );
    await pump(tester, '/communities/com-1/moderation');
    expect(find.text('2 images on the reported post'), findsOneWidget);
    expect(find.byType(ImageTile), findsNWidgets(2));
    await tester.tap(find.byType(ImageTile).first);
    await tester.pumpAndSettle();
    expect(find.byType(ImageViewerScreen), findsOneWidget);
    expect(find.text('Screenshot of a loan offer'), findsOneWidget);
  });
}
