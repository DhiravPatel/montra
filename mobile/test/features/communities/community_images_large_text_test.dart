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
import 'package:montra_mobile/core/files/file_source.dart';
import 'package:montra_mobile/core/files/file_uploader.dart';
import 'package:montra_mobile/features/communities/data/communities_api.dart';
import 'package:montra_mobile/features/communities/presentation/community_images.dart';
import 'package:montra_mobile/features/moderation/data/moderation_api.dart';

import '../../helpers/communities_fakes.dart';
import '../../helpers/files_fakes.dart';
import '../../helpers/moderation_fakes.dart';
import '../../helpers/router_app.dart';

/// The post composer with images and posts with images (feed, post page,
/// viewer, withheld and moderator states) at 200 % text in English and
/// Hindi lay out without overflow.
void main() {
  final Uint8List png = base64Decode(
    'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA'
    '60e6kgAAAABJRU5ErkJggg==',
  );
  late MockCommunitiesApi api;
  late MockModerationApi moderation;
  late MockFileUploader uploader;
  late MockFileDownloader downloader;
  late FakeFileSource source;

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
    when(() => api.deleteUpload(any())).thenAnswer((_) async {});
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
        throw const ApiException(
          kind: ApiErrorKind.server,
          code: ErrorObjectCode.unsupportedMediaType,
          statusCode: 422,
          details: <Detail>[Detail(code: 'location_metadata', message: 'm')],
        );
      }
      return FileDto.fromJson(
        fileDtoJson(id: 'f-${f.name}', purpose: 'community_media'),
      );
    });
    when(() => downloader.access(any(), variant: any(named: 'variant')))
        .thenAnswer((_) async => access());
    when(() => downloader.fetch(any())).thenAnswer(
      (_) async =>
          DownloadedFile(name: 'p.png', bytes: png, mimeType: 'image/png'),
    );
    final CommunityDto mod = community(myRole: 'moderator', canModerate: true);
    when(() => api.get(any())).thenAnswer((_) async => mod);
    final List<Map<String, Object?>> three = <Map<String, Object?>>[
      postImageJson('img-a', 0, alt: 'A whiteboard with the monthly budget'),
      postImageJson('img-b', 1, width: 900, height: 1600),
      postImageJson('img-c', 2),
    ];
    when(
      () => api.posts(
        any(),
        sort: any(named: 'sort'),
        q: any(named: 'q'),
        cursor: any(named: 'cursor'),
        limit: any(named: 'limit'),
      ),
    ).thenAnswer(
      (_) async => postsPage(<CommunityPostDto>[
        CommunityPostDto.fromJson(postJson(status: 'hidden', images: three)),
        CommunityPostDto.fromJson(
          postJson(
            id: 'post-2',
            status: 'removed',
            images: <Map<String, Object?>>[postImageJson('img-d', 0)],
          ),
        ),
        CommunityPostDto.fromJson(
          postJson(id: 'post-3', status: 'hidden', imageCount: 3),
        ),
      ]),
    );
    when(() => api.post(any())).thenAnswer(
      (_) async => postDetail(
        overrides: <String, Object?>{
          'mine': true,
          'images': <Object?>[
            ...three,
            postImageJson('img-e', 3, alt: 'Receipt'),
          ],
          'image_count': 4,
        },
      ),
    );
  });

  List<Override> overrides() => <Override>[
    communitiesApiProvider.overrideWithValue(api),
    moderationApiProvider.overrideWithValue(moderation),
    fileUploaderProvider.overrideWithValue(uploader),
    fileDownloaderProvider.overrideWithValue(downloader),
    fileSourceProvider.overrideWithValue(source),
  ];

  Future<GoRouter> pumpLarge(
    WidgetTester tester,
    Locale locale,
    String location,
  ) async {
    tester.view.physicalSize = const Size(1080, 2340);
    tester.view.devicePixelRatio = 3;
    tester.platformDispatcher.textScaleFactorTestValue = 2;
    addTearDown(tester.view.reset);
    addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
    final ({Widget app, GoRouter router}) r = routedApp(
      location,
      overrides: overrides(),
      locale: locale,
    );
    await tester.pumpWidget(r.app);
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull, reason: location);
    return r.router;
  }

  Future<void> scrollThrough(WidgetTester tester, String reason) async {
    for (int i = 0; i < 12; i++) {
      await tester.dragFrom(const Offset(180, 560), const Offset(0, -400));
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull, reason: '$reason, drag $i');
    }
  }

  for (final Locale locale in <Locale>[
    const Locale('en'),
    const Locale('hi'),
  ]) {
    testWidgets('the composer with four images fits at 200% text ($locale)', (
      WidgetTester tester,
    ) async {
      await pumpLarge(tester, locale, '/communities/com-1/posts/new');
      source.enqueue(<PickedFile>[
        for (final String n in <String>['1.png', 'gps.png', '3.png', '4.png'])
          PickedFile(name: n, bytes: png, mimeType: 'image/png'),
      ]);
      final Finder add = find.byIcon(Icons.add_photo_alternate_outlined);
      await tester.scrollUntilVisible(
        add,
        300,
        scrollable: find.byType(Scrollable).first,
      );
      await tester.pumpAndSettle();
      await tester.tap(add);
      await tester.pumpAndSettle();
      await tester.tap(find.byIcon(Icons.photo_library_outlined));
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull);
      // Four images, one refused for its location (explained in place).
      expect(find.byIcon(Icons.arrow_upward), findsNWidgets(4));
      expect(find.byIcon(Icons.refresh), findsNothing);
      await tester.enterText(
        find.byType(TextField).last,
        'A long description of the photo that wraps over several lines '
        'when the text is this large',
      );
      await tester.pumpAndSettle();
      await scrollThrough(tester, 'composer');
    });

    testWidgets('editing a post with images fits at 200% text ($locale)', (
      WidgetTester tester,
    ) async {
      final GoRouter router = await pumpLarge(tester, locale, '/posts/post-1');
      router.go('/posts/post-1/edit');
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull);
      await scrollThrough(tester, 'edit');
    });

    testWidgets('posts with images, withheld images and the viewer fit at '
        '200% text ($locale)', (WidgetTester tester) async {
      final GoRouter router = await pumpLarge(
        tester,
        locale,
        '/communities/com-1',
      );
      await scrollThrough(tester, 'feed');
      router.go('/posts/post-1');
      await tester.pumpAndSettle();
      // The gallery sits below the author row and body at this text size.
      await tester.scrollUntilVisible(
        find.byType(PostImageGallery),
        200,
        scrollable: find.byType(Scrollable).first,
      );
      await tester.pumpAndSettle();
      expect(find.byType(ImageTile), findsNWidgets(4));
      expect(tester.takeException(), isNull);
      await tester.ensureVisible(find.byType(ImageTile).first);
      await tester.pumpAndSettle();
      await tester.tap(find.byType(ImageTile).first);
      await tester.pumpAndSettle();
      expect(find.byType(ImageViewerScreen), findsOneWidget);
      expect(tester.takeException(), isNull);
      await tester.tap(find.byIcon(Icons.chevron_right));
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull);
      await tester.tap(find.byIcon(Icons.close));
      await tester.pumpAndSettle();
      await scrollThrough(tester, 'post');
    });
  }
}
