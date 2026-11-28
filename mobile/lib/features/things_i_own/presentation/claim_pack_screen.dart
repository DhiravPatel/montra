import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/files/file_export.dart';
import 'package:montra_mobile/core/files/file_widgets.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/formatting/file_size.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/things_i_own/application/things_i_own_providers.dart';
import 'package:montra_mobile/features/things_i_own/data/things_i_own_api.dart';
import 'package:montra_mobile/features/things_i_own/domain/things_i_own_codes.dart';
import 'package:montra_mobile/features/things_i_own/domain/things_i_own_display.dart';
import 'package:montra_mobile/features/things_i_own/presentation/things_i_own_widgets.dart';

/// The parts a claim pack can include, in the order they are offered.
const List<String> claimPackParts = <String>[
  'invoice',
  'warranty_card',
  'photos',
  'serial',
  'service_history',
  'issue_description',
];

/// Asks for a short-lived link to claim pack [packId] of item [itemId],
/// downloads the PDF at once (the link is never stored or shown) and opens
/// the share sheet.
Future<void> shareClaimPack(
  BuildContext context,
  WidgetRef ref,
  String itemId,
  String packId,
) async {
  final AppLocalizations l10n = context.l10n;
  try {
    final Access access = await ref
        .read(thingsIOwnApiProvider)
        .claimPackAccess(itemId, packId);
    final DownloadedFile file = await ref
        .read(fileDownloaderProvider)
        .fetch(access);
    if (context.mounted) {
      await shareDownloadedFile(context, ref, file);
    }
  } on ApiException catch (error) {
    if (context.mounted) {
      showSnack(context, thingsIOwnError(l10n, error));
    }
  }
}

/// One claim pack: what it includes, its size and expiry, and Share.
class ClaimPackTile extends ConsumerStatefulWidget {
  /// Creates the tile.
  const ClaimPackTile({required this.itemId, required this.pack, super.key});

  /// The item.
  final String itemId;

  /// The pack.
  final OwnedClaimPack pack;

  @override
  ConsumerState<ClaimPackTile> createState() => _ClaimPackTileState();
}

class _ClaimPackTileState extends ConsumerState<ClaimPackTile> {
  bool _busy = false;

  Future<void> _share() async {
    setState(() => _busy = true);
    await shareClaimPack(context, ref, widget.itemId, widget.pack.id);
    if (mounted) {
      setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final OwnedClaimPack p = widget.pack;
    final bool ready = !p.expired && p.fileId != null;
    return ListTile(
      leading: const ExcludeSemantics(
        child: Icon(Icons.picture_as_pdf_outlined),
      ),
      title: Text(
        l10n.tioClaimPackMade(formatDateTime(p.createdAt, locale: locale)),
      ),
      subtitle: Text(
        <String>[
          p.parts
              .map((OwnedClaimPackPartsItem x) => claimPartWord(l10n, x.json))
              .join(', '),
          if (p.sizeBytes != null) formatFileSize(l10n, p.sizeBytes),
          if (p.expired)
            l10n.tioClaimPackExpired
          else
            l10n.tioClaimPackExpires(
              formatDateTime(p.expiresAt, locale: locale),
            ),
        ].join(' · '),
      ),
      trailing: ready
          ? IconButton(
              tooltip: l10n.tioClaimPackShare,
              icon: _busy
                  ? const SizedBox.square(
                      dimension: 20,
                      child: CircularProgressIndicator(strokeWidth: 2),
                    )
                  : const Icon(Icons.ios_share),
              onPressed: _busy ? null : _share,
            )
          : null,
    );
  }
}

/// The claim flow: tick what goes into the claim pack (the item's name,
/// model, purchase date, seller and warranty dates are always included),
/// create it (no link is answered), then download it and share it through
/// the phone's share sheet. Nothing unticked is ever included, and there
/// is no public link.
class ClaimPackScreen extends ConsumerWidget {
  /// Creates the screen.
  const ClaimPackScreen({required this.itemId, this.claimId, super.key});

  /// The item.
  final String itemId;

  /// The claim the pack is for, if any.
  final String? claimId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<OwnedItemDetail> item = ref.watch(
      ownedItemProvider(itemId),
    );
    return Scaffold(
      appBar: AppBar(title: Text(l10n.tioClaimPackTitle)),
      body: OwnedValueView<OwnedItemDetail>(
        value: item,
        loadingLabel: l10n.tioLoadingItem,
        onRetry: () => ref.invalidate(ownedItemProvider(itemId)),
        data: (OwnedItemDetail d) => _ClaimPackForm(item: d, claimId: claimId),
      ),
    );
  }
}

class _ClaimPackForm extends ConsumerStatefulWidget {
  const _ClaimPackForm({required this.item, this.claimId});

  final OwnedItemDetail item;
  final String? claimId;

  @override
  ConsumerState<_ClaimPackForm> createState() => _ClaimPackFormState();
}

class _ClaimPackFormState extends ConsumerState<_ClaimPackForm> {
  final TextEditingController _issue = TextEditingController();
  final IdempotentSubmission _submission = IdempotentSubmission();
  final Set<String> _parts = <String>{'invoice', 'warranty_card'};
  late String? _claimId = widget.claimId;
  OwnedClaimPack? _created;
  String? _error;

  @override
  void initState() {
    super.initState();
    final String? id = widget.claimId;
    if (id != null) {
      for (final OwnedClaim c in widget.item.claims) {
        if (c.id == id && (c.issueDescription ?? '').isNotEmpty) {
          _issue.text = c.issueDescription!;
          _parts.add('issue_description');
        }
      }
    }
  }

  @override
  void dispose() {
    _issue.dispose();
    super.dispose();
  }

  Future<void> _create() async {
    final AppLocalizations l10n = context.l10n;
    setState(() => _error = null);
    if (_parts.isEmpty) {
      setState(() => _error = l10n.tioClaimPackNothing);
      return;
    }
    final String issue = _issue.text.trim();
    if (_parts.contains('issue_description') && issue.isEmpty) {
      setState(() => _error = l10n.tioClaimPackIssueNeeded);
      return;
    }
    final OwnedClaimPackInput input = OwnedClaimPackInput(
      parts: <OwnedClaimPackInputPartsItem>[
        for (final String p in claimPackParts)
          if (_parts.contains(p)) OwnedClaimPackInputPartsItem.fromJson(p),
      ],
      claimId: _claimId,
      issueDescription: _parts.contains('issue_description') ? issue : null,
    );
    final ThingsIOwnRevision revision = ref.read(
      thingsIOwnRevisionProvider.notifier,
    );
    try {
      final OwnedClaimPack pack = await ref
          .read(thingsIOwnApiProvider)
          .createClaimPack(
            widget.item.id,
            input,
            key: _submission.keyFor(input.toJson()),
          );
      _submission.reset();
      revision.bump();
      if (mounted) {
        setState(() => _created = pack);
      }
    } on ApiException catch (error) {
      if (!mounted) {
        return;
      }
      if (error.code == ErrorObjectCode.idempotencyConflict) {
        _submission.reset();
      }
      setState(() => _error = thingsIOwnError(l10n, error));
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final OwnedItemDetail item = widget.item;
    final OwnedClaimPack? created = _created;
    final String? error = _error;
    return ScrollableContent(
      children: <Widget>[
        Text(item.name, style: Theme.of(context).textTheme.titleLarge),
        const SizedBox(height: Insets.sm),
        NoticeBanner(message: l10n.tioClaimPackAlways),
        const SizedBox(height: Insets.md),
        if (created != null) ...<Widget>[
          NoticeBanner(
            tone: NoticeTone.success,
            title: l10n.tioClaimPackReady,
            message: l10n.tioClaimPackPrivate(
              formatDateTime(created.expiresAt, locale: locale),
            ),
          ),
          const SizedBox(height: Insets.md),
          SubmitButton(
            label: l10n.tioClaimPackShare,
            onPressed: () => shareClaimPack(context, ref, item.id, created.id),
          ),
          const SizedBox(height: Insets.lg),
        ],
        Semantics(
          header: true,
          child: Text(
            l10n.tioClaimPackChoose,
            style: Theme.of(context).textTheme.titleMedium,
          ),
        ),
        for (final String p in claimPackParts)
          CheckboxListTile(
            contentPadding: EdgeInsets.zero,
            value: _parts.contains(p),
            title: Text(claimPartWord(l10n, p)),
            onChanged: created != null
                ? null
                : (bool? on) => setState(() {
                    if (on ?? false) {
                      _parts.add(p);
                    } else {
                      _parts.remove(p);
                    }
                  }),
          ),
        if (_parts.contains('issue_description')) ...<Widget>[
          TextField(
            controller: _issue,
            enabled: created == null,
            maxLength: 2000,
            minLines: 3,
            maxLines: 6,
            decoration: InputDecoration(
              labelText: l10n.tioClaimIssue,
              helperText: l10n.tioNoSecretsHelp,
              helperMaxLines: 2,
            ),
          ),
          const SizedBox(height: Insets.sm),
        ],
        if (item.claims.isNotEmpty) ...<Widget>[
          const SizedBox(height: Insets.sm),
          Text(
            l10n.tioClaimPackForClaim,
            style: Theme.of(context).textTheme.labelLarge,
          ),
          Wrap(
            spacing: Insets.sm,
            runSpacing: Insets.xs,
            children: <Widget>[
              ChoiceChip(
                label: Text(l10n.tioClaimPackNoClaim),
                selected: _claimId == null,
                onSelected: created != null
                    ? null
                    : (_) => setState(() => _claimId = null),
              ),
              for (final OwnedClaim c in item.claims)
                ChoiceChip(
                  label: Text(
                    '${claimKindLabel(l10n, c.kind.json)} · '
                    '${LocalDates.display(c.openedOn, locale: locale)}',
                  ),
                  selected: _claimId == c.id,
                  onSelected: created != null
                      ? null
                      : (_) => setState(() => _claimId = c.id),
                ),
            ],
          ),
        ],
        if (error != null) ...<Widget>[
          const SizedBox(height: Insets.md),
          NoticeBanner(tone: NoticeTone.error, message: error),
        ],
        if (created == null) ...<Widget>[
          const SizedBox(height: Insets.lg),
          SubmitButton(label: l10n.tioClaimPackCreate, onPressed: _create),
        ],
        if (item.claimPacks.isNotEmpty) ...<Widget>[
          const SizedBox(height: Insets.lg),
          Semantics(
            header: true,
            child: Text(
              l10n.tioClaimPacksTitle,
              style: Theme.of(context).textTheme.titleMedium,
            ),
          ),
          for (final OwnedClaimPack p in item.claimPacks)
            ClaimPackTile(itemId: item.id, pack: p),
        ],
        if (item.claims.isNotEmpty) ...<Widget>[
          const SizedBox(height: Insets.lg),
          Semantics(
            header: true,
            child: Text(
              l10n.tioClaimsTitle,
              style: Theme.of(context).textTheme.titleMedium,
            ),
          ),
          for (final OwnedClaim c in item.claims)
            ListTile(
              contentPadding: EdgeInsets.zero,
              title: Text(
                '${claimKindLabel(l10n, c.kind.json)} · '
                '${claimStatusLabel(l10n, c.status.json)}',
              ),
              subtitle: Text(
                l10n.tioClaimOpenedOnValue(
                  LocalDates.display(c.openedOn, locale: locale),
                ),
              ),
            ),
        ],
      ],
    );
  }
}
