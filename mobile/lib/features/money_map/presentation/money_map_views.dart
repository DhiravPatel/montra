import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/files/file_export.dart';
import 'package:montra_mobile/core/files/file_widgets.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/money_map/application/money_map_providers.dart';
import 'package:montra_mobile/features/money_map/data/money_map_api.dart';
import 'package:montra_mobile/features/money_map/domain/money_map_display.dart';
import 'package:montra_mobile/features/money_map/presentation/money_map_widgets.dart';

/// The access log: every view and download by a contact, requests,
/// decisions, shares, revokes and check-ins, newest first.
class MoneyMapAccessLogScreen extends ConsumerWidget {
  /// Creates the screen.
  const MoneyMapAccessLogScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<List<MoneyMapAccessEntry>> value = ref.watch(
      moneyMapAccessLogProvider,
    );
    return Scaffold(
      appBar: AppBar(title: Text(l10n.mmAccessLogTitle)),
      body: MoneyMapAsyncView<List<MoneyMapAccessEntry>>(
        value: value,
        onRetry: () => ref.invalidate(moneyMapAccessLogProvider),
        isEmpty: (List<MoneyMapAccessEntry> l) => l.isEmpty,
        empty: ListView(
          children: <Widget>[
            MessageStateView(icon: Icons.history, title: l10n.mmAccessLogEmpty),
            const ContentFrame(child: MoneyMapDisclaimer()),
          ],
        ),
        data: (List<MoneyMapAccessEntry> list) => ListView(
          children: <Widget>[
            ContentFrame(child: Text(l10n.mmAccessLogSubtitle)),
            const ContentFrame(child: MoneyMapDisclaimer()),
            for (final MoneyMapAccessEntry e in list)
              ListTile(
                leading: ExcludeSemantics(
                  child: Icon(switch (e.action) {
                    MoneyMapAccessEntryAction.viewed => Icons.visibility,
                    MoneyMapAccessEntryAction.downloaded => Icons.download,
                    MoneyMapAccessEntryAction.requested => Icons.front_hand,
                    _ => Icons.history,
                  }),
                ),
                title: Text(moneyMapAccessText(l10n, e)),
                subtitle: Text(
                  formatDateTime(e.at, locale: moneyMapLocale(context)),
                ),
              ),
          ],
        ),
      ),
    );
  }
}

/// "Preview as {contact}": exactly the copy they would get now. When the
/// server masked text that looked like a full number, a password or an ID
/// (here and in every copy), the preview says so, per section too.
class MoneyMapPreviewScreen extends ConsumerWidget {
  /// Creates the screen for contact [contactId].
  const MoneyMapPreviewScreen({required this.contactId, super.key});

  /// The trusted contact.
  final String contactId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<MoneyMapDocument> value = ref.watch(
      moneyMapPreviewProvider(contactId),
    );
    // "Preview as {name}" once the home (which lists the contacts) is here.
    final String? name = ref
        .watch(moneyMapHomeProvider)
        .value
        ?.contacts
        .where((MoneyMapContact c) => c.id == contactId)
        .firstOrNull
        ?.displayName;
    return Scaffold(
      appBar: AppBar(
        title: Text(
          name == null ? l10n.mmPreviewTitle : l10n.mmPreviewAs(name),
        ),
      ),
      body: MoneyMapAsyncView<MoneyMapDocument>(
        value: value,
        onRetry: () => ref.invalidate(moneyMapPreviewProvider(contactId)),
        data: (MoneyMapDocument d) =>
            MoneyMapDocumentView(document: d, explainMasked: true),
      ),
    );
  }
}

/// "People who trust you": each person's state (nothing visible, can
/// request, waiting, released), accept or decline, request access and
/// open a released copy, with the legal disclaimer. Before release only the
/// person's name shows, and nothing says whether they are active.
class MoneyMapTrustedScreen extends ConsumerWidget {
  /// Creates the screen.
  const MoneyMapTrustedScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<List<MoneyMapTrustedPerson>> value = ref.watch(
      moneyMapTrustedProvider,
    );
    Future<void> refresh() async {
      ref.invalidate(moneyMapTrustedProvider);
      try {
        await ref.read(moneyMapTrustedProvider.future);
      } on Object {
        // Shown by the view.
      }
    }

    return Scaffold(
      appBar: AppBar(title: Text(l10n.mmTrustedTitle)),
      body: MoneyMapAsyncView<List<MoneyMapTrustedPerson>>(
        value: value,
        owner: false,
        onRetry: refresh,
        isEmpty: (List<MoneyMapTrustedPerson> l) => l.isEmpty,
        empty: ListView(
          children: <Widget>[
            MessageStateView(
              icon: Icons.people_alt_outlined,
              title: l10n.mmTrustedEmpty,
              body: l10n.mmTrustedEmptyBody,
            ),
            ContentFrame(child: Text(l10n.mmTrustedIntro)),
            const ContentFrame(child: MoneyMapDisclaimer()),
          ],
        ),
        data: (List<MoneyMapTrustedPerson> list) => RefreshIndicator(
          onRefresh: refresh,
          child: ListView(
            physics: const AlwaysScrollableScrollPhysics(),
            children: <Widget>[
              ContentFrame(child: Text(l10n.mmTrustedIntro)),
              const ContentFrame(child: MoneyMapDisclaimer()),
              for (final MoneyMapTrustedPerson p in list)
                ContentFrame(child: MoneyMapTrustedCard(person: p)),
            ],
          ),
        ),
      ),
    );
  }
}

/// One person who named the user as a trusted contact.
class MoneyMapTrustedCard extends ConsumerWidget {
  /// Creates the card.
  const MoneyMapTrustedCard({required this.person, super.key});

  /// The person.
  final MoneyMapTrustedPerson person;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final MoneyMapTrustedPerson p = person;
    final (String stateText, StatusTone tone) = moneyMapTrustedStateLabel(
      l10n,
      p.state,
    );
    final MoneyMapTrustedController ctrl = ref.read(
      moneyMapTrustedProvider.notifier,
    );
    final bool invited = p.status == MoneyMapTrustedPersonStatus.invited;
    return Card(
      margin: const EdgeInsets.symmetric(vertical: Insets.xs),
      key: Key('moneyMap.trusted.${p.contactId ?? p.snapshotId}'),
      child: Padding(
        padding: const EdgeInsets.all(Insets.md),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: <Widget>[
            // Wraps at large text sizes instead of overflowing.
            Wrap(
              spacing: Insets.sm,
              runSpacing: Insets.xs,
              crossAxisAlignment: WrapCrossAlignment.center,
              children: <Widget>[
                Semantics(
                  header: true,
                  child: Text(
                    p.ownerName,
                    style: Theme.of(context).textTheme.titleMedium,
                  ),
                ),
                StatusLabel(text: stateText, tone: tone),
              ],
            ),
            const SizedBox(height: Insets.sm),
            Text(switch (p.state) {
              _ when invited => l10n.mmTrustedInvitedBody(p.ownerName),
              MoneyMapTrustedPersonState.canRequest =>
                l10n.mmTrustedCanRequestBody,
              MoneyMapTrustedPersonState.waiting =>
                p.requested
                    ? l10n.mmTrustedWaitingMine(p.ownerName)
                    : l10n.mmTrustedWaitingBody,
              MoneyMapTrustedPersonState.released => l10n.mmTrustedReleasedBody(
                p.snapshotAt == null
                    ? ''
                    : moneyMapDate(context, p.snapshotAt!),
              ),
              MoneyMapTrustedPersonState.nothingVisible ||
              MoneyMapTrustedPersonState.unrecognized =>
                l10n.mmTrustedNothingBody,
            }),
            // Accept or decline: what being a trusted contact means.
            if (invited) ...<Widget>[
              const SizedBox(height: Insets.xs),
              Text(l10n.mmTrustedExplainer),
            ],
            if (p.requestBlockedUntil != null)
              Text(
                l10n.mmTrustedBlocked(
                  moneyMapDate(context, p.requestBlockedUntil!),
                ),
              ),
            const SizedBox(height: Insets.sm),
            Wrap(
              spacing: Insets.sm,
              runSpacing: Insets.sm,
              children: <Widget>[
                if (invited) ...<Widget>[
                  FilledButton(
                    key: Key('moneyMap.trusted.accept.${p.contactId}'),
                    onPressed: () => runMoneyMapAction(
                      context,
                      () => ctrl.respond(p, accept: true),
                      success: l10n.mmTrustedAccepted,
                    ),
                    child: Text(l10n.mmAccept),
                  ),
                  OutlinedButton(
                    key: Key('moneyMap.trusted.decline.${p.contactId}'),
                    onPressed: () => runMoneyMapAction(
                      context,
                      () => ctrl.respond(p, accept: false),
                      success: l10n.mmTrustedDeclined,
                    ),
                    child: Text(l10n.mmDecline),
                  ),
                ],
                if (p.canRequest)
                  FilledButton.icon(
                    key: Key('moneyMap.trusted.request.${p.contactId}'),
                    icon: const Icon(Icons.front_hand_outlined),
                    label: Text(l10n.mmRequestAccess),
                    onPressed: () => _request(context, ctrl, p),
                  ),
                if (p.snapshotId != null)
                  FilledButton.icon(
                    key: Key('moneyMap.trusted.open.${p.snapshotId}'),
                    icon: const Icon(Icons.visibility_outlined),
                    // Says whose copy it opens to a screen reader.
                    label: Semantics(
                      label: l10n.mmOpenCopyNamed(p.ownerName),
                      child: ExcludeSemantics(child: Text(l10n.mmOpenCopy)),
                    ),
                    onPressed: () =>
                        context.push(AppRoutes.moneyMapSnapshot(p.snapshotId!)),
                  ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

Future<void> _request(
  BuildContext context,
  MoneyMapTrustedController ctrl,
  MoneyMapTrustedPerson p,
) async {
  final AppLocalizations l10n = context.l10n;
  final bool? sent = await showDialog<bool>(
    context: context,
    builder: (BuildContext context) => _RequestDialog(person: p, ctrl: ctrl),
  );
  if ((sent ?? false) && context.mounted) {
    showSnack(context, l10n.mmRequested);
  }
}

/// "Request access" with an optional note. Sends the request itself, so a
/// refused note (`contains_secret`) shows under the note and other answers
/// (`already_requested`, `request_blocked`, `not_requestable`) in the
/// dialog. Pops true once sent, nothing when cancelled.
class _RequestDialog extends StatefulWidget {
  const _RequestDialog({required this.person, required this.ctrl});

  final MoneyMapTrustedPerson person;
  final MoneyMapTrustedController ctrl;

  @override
  State<_RequestDialog> createState() => _RequestDialogState();
}

class _RequestDialogState extends State<_RequestDialog> {
  final TextEditingController _note = TextEditingController();

  /// One request per dialog, so a retry after a lost answer is not sent
  /// twice.
  final String _key = Idempotency.generateKey();
  bool _busy = false;
  String? _noteError;
  String? _error;

  @override
  void dispose() {
    _note.dispose();
    super.dispose();
  }

  Future<void> _send() async {
    final AppLocalizations l10n = context.l10n;
    final String note = _note.text.trim();
    setState(() {
      _busy = true;
      _noteError = null;
      _error = null;
    });
    try {
      await widget.ctrl.request(
        widget.person,
        note: note.isEmpty ? null : note,
        key: _key,
      );
      if (mounted) {
        Navigator.of(context).pop(true);
      }
    } on Object catch (error) {
      if (!mounted) {
        return;
      }
      final (Map<String, String> fields, String? general) = moneyMapFormErrors(
        l10n,
        error,
      );
      setState(() {
        _busy = false;
        _noteError = fields['note'];
        final List<String> rest = <String>[
          for (final MapEntry<String, String> f in fields.entries)
            if (f.key != 'note') f.value,
          ?general,
        ];
        _error = rest.isEmpty ? null : rest.join('\n');
      });
      if (error is! ApiException ||
          error.code != ErrorObjectCode.validationError) {
        // Already asked, blocked or no longer possible: show the state now.
        widget.ctrl.reload();
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return AlertDialog(
      title: Text(l10n.mmRequestTitle(widget.person.ownerName)),
      content: SingleChildScrollView(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: <Widget>[
            Text(l10n.mmRequestBody),
            const MoneyMapSecretHint(),
            TextField(
              key: const Key('moneyMap.request.note'),
              controller: _note,
              enabled: !_busy,
              maxLength: 500,
              minLines: 1,
              maxLines: 3,
              decoration: InputDecoration(
                labelText: l10n.mmRequestNote,
                helperText: l10n.mmSecretFieldHint,
                errorText: _noteError,
              ),
            ),
            if (_error != null)
              NoticeBanner(
                key: const Key('moneyMap.request.error'),
                message: _error!,
                tone: NoticeTone.error,
              ),
          ],
        ),
      ),
      actions: <Widget>[
        TextButton(
          onPressed: _busy ? null : () => Navigator.of(context).pop(),
          child: Text(l10n.actionCancel),
        ),
        FilledButton(
          key: const Key('moneyMap.request.send'),
          onPressed: _busy ? null : _send,
          child: Text(l10n.mmRequestAccess),
        ),
      ],
    );
  }
}

/// A copy shared with the user: "Snapshot as of {date}", the permitted
/// sections, and the watermarked PDF download (fetched with the signed-in
/// client and handed to the share sheet). Every view and download is in
/// the person's access log, and the screen says so. A revoked, purged or
/// never-shared copy answers 404: "This copy is not available".
class MoneyMapSnapshotScreen extends ConsumerWidget {
  /// Creates the screen for snapshot [snapshotId].
  const MoneyMapSnapshotScreen({required this.snapshotId, super.key});

  /// The copy.
  final String snapshotId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<MoneyMapDocument> value = ref.watch(
      moneyMapSnapshotProvider(snapshotId),
    );
    final MoneyMapDocument? doc = value.hasError ? null : value.value;
    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.mmSnapshotTitle),
        actions: <Widget>[if (doc != null) _PdfButton(snapshotId: snapshotId)],
      ),
      body: MoneyMapAsyncView<MoneyMapDocument>(
        value: value,
        owner: false,
        notFoundTitle: l10n.mmSnapshotNotFound,
        notFoundBody: l10n.mmSnapshotNotFoundBody,
        onRetry: () => ref.invalidate(moneyMapSnapshotProvider(snapshotId)),
        data: (MoneyMapDocument d) =>
            MoneyMapDocumentView(document: d, notice: l10n.mmSnapshotLogged),
      ),
    );
  }
}

/// Downloads the watermarked PDF and opens the share sheet; shows progress
/// while it is prepared and says why when it fails.
class _PdfButton extends ConsumerStatefulWidget {
  const _PdfButton({required this.snapshotId});

  final String snapshotId;

  @override
  ConsumerState<_PdfButton> createState() => _PdfButtonState();
}

class _PdfButtonState extends ConsumerState<_PdfButton> {
  bool _busy = false;

  Future<void> _download() async {
    final AppLocalizations l10n = context.l10n;
    setState(() => _busy = true);
    showSnack(context, l10n.mmDownloading);
    try {
      final DownloadedFile file = await ref
          .read(moneyMapApiProvider)
          .snapshotPdf(widget.snapshotId);
      if (mounted) {
        await shareDownloadedFile(context, ref, file);
      }
    } on Object catch (error) {
      if (mounted) {
        showSnack(context, moneyMapErrorText(l10n, error));
      }
      if (isMoneyMapNotFound(error)) {
        // Access was withdrawn: the screen says so.
        ref.invalidate(moneyMapSnapshotProvider(widget.snapshotId));
      }
    } finally {
      if (mounted) {
        setState(() => _busy = false);
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    if (_busy) {
      return Semantics(
        label: l10n.mmDownloading,
        liveRegion: true,
        child: const Padding(
          padding: EdgeInsets.all(Insets.md),
          child: SizedBox.square(
            dimension: 24,
            child: CircularProgressIndicator(strokeWidth: 2),
          ),
        ),
      );
    }
    return IconButton(
      key: const Key('moneyMap.snapshot.pdf'),
      tooltip: l10n.mmDownloadPdf,
      icon: const Icon(Icons.picture_as_pdf_outlined),
      onPressed: _download,
    );
  }
}
