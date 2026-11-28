import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/files/file_policy.dart';
import 'package:montra_mobile/core/files/file_source.dart';
import 'package:montra_mobile/core/files/file_widgets.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/people/application/people_providers.dart';
import 'package:montra_mobile/features/receipts/presentation/file_actions.dart';
import 'package:montra_mobile/features/splitwise_import/application/splitwise_import_providers.dart';
import 'package:montra_mobile/features/splitwise_import/data/splitwise_import_api.dart';
import 'package:montra_mobile/features/splitwise_import/domain/splitwise_import_display.dart';
import 'package:montra_mobile/features/splitwise_import/presentation/splitwise_load_error.dart';

/// Starts a Splitwise import (`/groups/{id}/splitwise-import/new`): pick
/// the group's CSV export, upload it (`splitwise_import`, with progress)
/// and read it into a draft (`POST /groups/{id}/splitwise-imports` with an
/// `Idempotency-Key`). The draft then opens for matching names. A file
/// still being checked for malware can be read again without uploading it
/// a second time.
class SplitwiseImportNewScreen extends ConsumerStatefulWidget {
  /// Creates the screen for group [groupId].
  const SplitwiseImportNewScreen({required this.groupId, super.key});

  /// The group.
  final String groupId;

  @override
  ConsumerState<SplitwiseImportNewScreen> createState() =>
      _SplitwiseImportNewScreenState();
}

class _SplitwiseImportNewScreenState
    extends ConsumerState<SplitwiseImportNewScreen> {
  static const UploadPurpose _purpose = UploadPurpose.splitwiseImport;

  PickedFile? _file;

  /// The upload of [_file], kept so reading it again (after a scan that was
  /// still running) does not upload the same file again.
  FileDto? _uploaded;

  /// One key per uploaded file: a retry after a lost answer returns the
  /// draft created the first time.
  final IdempotentSubmission _createKey = IdempotentSubmission();

  String? _fileError;
  String? _error;
  String? _requestId;
  bool _retryable = false;

  Future<void> _pickFile() async {
    final PickedFile? picked = await pickFileFor(
      context,
      ref,
      purpose: _purpose,
      origin: FileOrigin.files,
    );
    if (picked != null && mounted) {
      setState(() {
        _file = picked;
        _uploaded = null;
        _fileError = null;
        _error = null;
        _requestId = null;
        _retryable = false;
      });
    }
  }

  Future<void> _start() async {
    final AppLocalizations l10n = context.l10n;
    final GoRouter router = GoRouter.of(context);
    setState(() {
      _error = null;
      _requestId = null;
      _retryable = false;
      _fileError = _file == null ? l10n.swiFileRequired : null;
    });
    final PickedFile? picked = _file;
    if (picked == null) {
      return;
    }
    final FileDto? file =
        _uploaded ??
        await uploadWithProgress(context, file: picked, purpose: _purpose);
    if (file == null || !mounted) {
      return;
    }
    _uploaded = file;
    try {
      final SplitwiseBatchDto batch = await ref
          .read(splitwiseImportApiProvider)
          .create(
            widget.groupId,
            file.id,
            key: _createKey.keyFor(<String, Object?>{'file_id': file.id}),
          );
      _createKey.reset();
      ref.read(splitwiseImportRevisionProvider.notifier).bump();
      unawaited(
        router.pushReplacement(
          AppRoutes.groupSplitwiseImportBatch(widget.groupId, batch.id),
        ),
      );
    } on ApiException catch (error) {
      if (error.code == ErrorObjectCode.idempotencyConflict) {
        _createKey.reset();
      }
      final String? code = error.details
          .map((Detail d) => d.code)
          .whereType<String>()
          .firstOrNull;
      final bool scanPending = code == 'file_scan_pending';
      if (!scanPending) {
        // Another file is needed (unreadable, infected, refused): the next
        // attempt uploads again.
        _uploaded = null;
        _createKey.reset();
      }
      if (mounted) {
        setState(() {
          _error = describeSplitwiseError(l10n, error);
          _requestId = requestIdOf(error);
          _retryable = scanPending;
        });
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<GroupDetail> group = ref.watch(
      groupDetailProvider(widget.groupId),
    );
    return Scaffold(
      appBar: AppBar(title: Text(l10n.swiNewTitle)),
      body: group.hasError && !group.isLoading
          ? SplitwiseLoadError(
              error: group.error!,
              onRetry: () =>
                  ref.invalidate(groupDetailProvider(widget.groupId)),
              groupId: widget.groupId,
            )
          : AsyncValueView<GroupDetail>(
              value: group,
              onRetry: () =>
                  ref.invalidate(groupDetailProvider(widget.groupId)),
              data: (GroupDetail g) {
                if (!canImportSplitwise(g)) {
                  return MessageStateView(
                    icon: Icons.lock_outline,
                    title: l10n.errorPermissionTitle,
                    body: g.status == GroupDetailStatus.archived
                        ? l10n.swiArchivedNote
                        : l10n.swiBlockNotAdmin,
                  );
                }
                return _form(context, l10n);
              },
            ),
    );
  }

  Widget _form(BuildContext context, AppLocalizations l10n) {
    final PickedFile? file = _file;
    final String? error = _error;
    return ScrollableContent(
      children: <Widget>[
        Text(l10n.swiNewIntro),
        const SizedBox(height: Insets.md),
        NoticeBanner(message: l10n.swiNewPrivacy),
        const SizedBox(height: Insets.md),
        if (error != null) ...<Widget>[
          NoticeBanner(
            tone: _retryable ? NoticeTone.warning : NoticeTone.error,
            message: error,
            requestId: _requestId,
          ),
          const SizedBox(height: Insets.md),
        ],
        SelectorField(
          label: l10n.swiFileLabel,
          icon: Icons.upload_file_outlined,
          value: file?.name,
          placeholder: l10n.swiChooseFile,
          helperText: acceptedFilesText(l10n, _purpose),
          errorText: _fileError,
          onTap: _pickFile,
        ),
        const SizedBox(height: Insets.lg),
        SubmitButton(
          label: _retryable ? l10n.swiReadAgain : l10n.swiReadFile,
          icon: _retryable ? Icons.refresh : Icons.upload,
          onPressed: _start,
        ),
        const SizedBox(height: Insets.lg),
      ],
    );
  }
}
