import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/privacy/application/privacy_providers.dart';
import 'package:montra_mobile/features/privacy/data/privacy_api.dart';
import 'package:montra_mobile/features/social/application/social_providers.dart';
import 'package:montra_mobile/features/social/data/contacts_source.dart';
import 'package:montra_mobile/features/social/data/social_api.dart';
import 'package:montra_mobile/features/social/domain/contact_hashing.dart';
import 'package:montra_mobile/features/social/domain/social_display.dart';
import 'package:montra_mobile/features/social/presentation/person_widgets.dart';

/// "Find friends from your contacts" (FRND-003), on the Find tab.
///
/// The address book is read only after the person gave the two-sided
/// `contacts_discovery` consent and tapped Find; emails and numbers are
/// hashed on the device and only the hashes are sent. The section states
/// what is hashed, what is stored, that matching is two-sided, how to
/// withdraw, and that contacts are never uploaded or kept, and shows an
/// explicit state when the contacts permission is refused.
class ContactDiscoverySection extends ConsumerWidget {
  /// Creates the section.
  const ContactDiscoverySection({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<ContactDiscoveryDto> state = ref.watch(
      contactDiscoveryProvider,
    );
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(Insets.md),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: <Widget>[
            Text(
              l10n.contactsTitle,
              style: Theme.of(context).textTheme.titleMedium,
            ),
            const SizedBox(height: Insets.xs),
            Text(l10n.contactsIntro),
            const SizedBox(height: Insets.md),
            switch (state) {
              AsyncData<ContactDiscoveryDto>(:final ContactDiscoveryDto value)
                  when !value.available =>
                NoticeBanner(message: l10n.contactsUnavailable),
              AsyncData<ContactDiscoveryDto>(
                :final ContactDiscoveryDto value,
              ) =>
                _Body(state: value),
              AsyncError<ContactDiscoveryDto>(:final Object error) =>
                NoticeBanner(
                  tone: NoticeTone.error,
                  message: describeError(l10n, error),
                  requestId: requestIdOf(error),
                  action: TextButton(
                    onPressed: () => ref.invalidate(contactDiscoveryProvider),
                    child: Text(l10n.actionRetry),
                  ),
                ),
              _ => const Center(child: CircularProgressIndicator()),
            },
          ],
        ),
      ),
    );
  }
}

class _Body extends ConsumerStatefulWidget {
  const _Body({required this.state});

  final ContactDiscoveryDto state;

  @override
  ConsumerState<_Body> createState() => _BodyState();
}

enum _Phase { idle, reading, matching }

class _BodyState extends ConsumerState<_Body> {
  late final TextEditingController _phone = TextEditingController(
    text: widget.state.phoneNumber ?? '',
  );
  bool _consentBusy = false;
  bool _phoneBusy = false;
  String? _phoneError;
  _Phase _phase = _Phase.idle;
  ContactsAccess? _access;
  List<ContactMatchDto>? _matches;
  int _sent = 0;
  int _skipped = 0;
  bool _capped = false;
  Object? _error;

  ContactDiscoveryDto get _state => widget.state;

  @override
  void dispose() {
    _phone.dispose();
    super.dispose();
  }

  Future<void> _changeConsent(bool on) async {
    final AppLocalizations l10n = context.l10n;
    setState(() => _consentBusy = true);
    try {
      final PrivacyApi api = ref.read(privacyApiProvider);
      if (on) {
        // The API accepts only the current wording; the state names it.
        final String version =
            ref
                .read(legalProvider)
                .value
                ?.consents
                .where(
                  (ConsentVersionDto v) =>
                      v.typeValue == ConsentVersionDtoType.contactsDiscovery,
                )
                .firstOrNull
                ?.version ??
            _state.consentVersion;
        await api.grant(
          MeConsentsGrantRequestConsentType.contactsDiscovery,
          version,
        );
      } else {
        await api.revoke(ConsentVersionDtoType.contactsDiscovery.json);
      }
      ref
        ..invalidate(contactDiscoveryProvider)
        ..invalidate(consentsProvider);
      if (mounted) {
        showSnack(context, on ? l10n.contactsTurnedOn : l10n.contactsTurnedOff);
      }
    } on ApiException catch (error) {
      if (error.code == ErrorObjectCode.validationError) {
        ref.invalidate(legalProvider);
      }
      if (mounted) {
        showSnack(context, describeError(l10n, error));
      }
    } finally {
      if (mounted) {
        setState(() => _consentBusy = false);
      }
    }
  }

  Future<void> _savePhone(String value) async {
    final AppLocalizations l10n = context.l10n;
    setState(() {
      _phoneBusy = true;
      _phoneError = null;
    });
    try {
      final ProfileDto profile = await ref
          .read(socialApiProvider)
          .updateProfile(ProfilePatch(phoneNumber: value));
      _phone.text = profile.phoneNumber ?? '';
      ref
        ..invalidate(contactDiscoveryProvider)
        ..invalidate(myProfileProvider);
      if (mounted) {
        showSnack(
          context,
          value.isEmpty ? l10n.contactsPhoneRemoved : l10n.contactsPhoneSaved,
        );
      }
    } on ApiException catch (error) {
      final bool invalid = error.details.any(
        (Detail d) => d.field == 'body.phone_number',
      );
      if (mounted) {
        setState(
          () => _phoneError = invalid
              ? l10n.contactsPhoneInvalid
              : describeError(l10n, error),
        );
      }
    } finally {
      if (mounted) {
        setState(() => _phoneBusy = false);
      }
    }
  }

  Future<void> _find() async {
    if (_phase != _Phase.idle) {
      return;
    }
    setState(() {
      _error = null;
      _matches = null;
      _phase = _Phase.reading;
    });
    final ContactsSource source = ref.read(contactsSourceProvider);
    try {
      // The permission is asked for only now, after consent and a tap.
      final ContactsAccess access = await source.requestAccess();
      if (!mounted) {
        return;
      }
      if (access != ContactsAccess.granted) {
        setState(() {
          _access = access;
          _phase = _Phase.idle;
        });
        return;
      }
      final String? region = ref
          .read(myProfileProvider)
          .value
          ?.preferences
          .country;
      final ({List<NormalizedContact> contacts, int skipped}) read =
          await source.read(region);
      if (!mounted) {
        return;
      }
      if (read.contacts.isEmpty) {
        setState(() {
          _access = access;
          _skipped = read.skipped;
          _sent = 0;
          _matches = const <ContactMatchDto>[];
          _phase = _Phase.idle;
        });
        return;
      }
      setState(() => _phase = _Phase.matching);
      // Hashed here; the names, addresses and numbers stay on the device.
      final List<String> hashes = hashContacts(read.contacts);
      final List<ContactMatchDto> found = await ref
          .read(socialApiProvider)
          .matchContacts(hashes);
      ref.invalidate(contactDiscoveryProvider);
      if (mounted) {
        setState(() {
          _access = access;
          _matches = found;
          _sent = hashes.length;
          _skipped = read.skipped;
          _capped = read.contacts.length > contactHashLimit;
          _phase = _Phase.idle;
        });
      }
    } on ApiException catch (error) {
      if (mounted) {
        setState(() {
          _error = error;
          _phase = _Phase.idle;
        });
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ContactDiscoveryDto s = _state;
    final List<String> kinds = <String>[
      for (final String k in s.findableBy)
        k == 'phone' ? l10n.contactsKindPhone : l10n.contactsKindEmail,
    ];
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        Text(l10n.contactsHow, style: Theme.of(context).textTheme.titleSmall),
        const SizedBox(height: Insets.xs),
        _Bullet(l10n.contactsHowHashed),
        _Bullet(l10n.contactsHowStored),
        _Bullet(l10n.contactsHowTwoSided),
        _Bullet(l10n.contactsHowWithdraw),
        const SizedBox(height: Insets.sm),
        SwitchListTile(
          contentPadding: EdgeInsets.zero,
          value: s.consented,
          title: Text(l10n.contactsConsentLabel),
          subtitle: Text(
            s.consented
                ? l10n.contactsConsentOnBody
                : l10n.contactsConsentOffBody,
          ),
          onChanged: _consentBusy ? null : _changeConsent,
        ),
        Text(
          kinds.isEmpty
              ? l10n.contactsFindableByNone
              : l10n.contactsFindableBy(kinds.join(', ')),
        ),
        const Divider(height: Insets.lg),
        Text(
          l10n.contactsPhoneTitle,
          style: Theme.of(context).textTheme.titleSmall,
        ),
        const SizedBox(height: Insets.xs),
        Text(l10n.contactsPhoneOptional),
        const SizedBox(height: Insets.sm),
        TextField(
          controller: _phone,
          keyboardType: TextInputType.phone,
          autocorrect: false,
          maxLength: 32,
          decoration: InputDecoration(
            labelText: l10n.contactsPhoneLabel,
            helperText: l10n.contactsPhoneHelp,
            errorText: _phoneError,
          ),
        ),
        Wrap(
          spacing: Insets.sm,
          children: <Widget>[
            SubmitButton(
              label: l10n.contactsPhoneSave,
              kind: SubmitButtonKind.outlined,
              busy: _phoneBusy,
              onPressed: () => _savePhone(_phone.text.trim()),
            ),
            if (s.phoneNumber != null)
              TextButton(
                onPressed: _phoneBusy ? null : () => _savePhone(''),
                child: Text(l10n.contactsPhoneRemove),
              ),
          ],
        ),
        const Divider(height: Insets.lg),
        Text(l10n.contactsPermissionNote),
        const SizedBox(height: Insets.sm),
        SubmitButton(
          label: l10n.contactsFind,
          icon: Icons.contacts_outlined,
          busy: _phase != _Phase.idle,
          onPressed: s.consented ? _find : null,
        ),
        const SizedBox(height: Insets.xs),
        Text(
          s.consented
              ? l10n.contactsRemaining(s.remainingToday)
              : l10n.contactsNeedConsent,
          style: Theme.of(context).textTheme.bodySmall,
        ),
        const SizedBox(height: Insets.sm),
        ..._results(l10n),
      ],
    );
  }

  List<Widget> _results(AppLocalizations l10n) {
    final Object? error = _error;
    if (error != null) {
      final String message = switch (error) {
        ApiException(code: ErrorObjectCode.rateLimited) =>
          l10n.contactsRateLimited,
        ApiException(code: ErrorObjectCode.consentRequired) =>
          l10n.contactsConsentRequired,
        _ => describeError(l10n, error),
      };
      return <Widget>[
        NoticeBanner(
          tone: NoticeTone.error,
          title: l10n.contactsError,
          message: message,
          requestId: requestIdOf(error),
        ),
      ];
    }
    if (_access == ContactsAccess.denied ||
        _access == ContactsAccess.permanentlyDenied) {
      return <Widget>[
        NoticeBanner(
          tone: NoticeTone.warning,
          title: l10n.contactsPermissionDenied,
          message: l10n.contactsPermissionDeniedBody,
          action: _access == ContactsAccess.permanentlyDenied
              ? TextButton(
                  onPressed: () =>
                      ref.read(contactsSourceProvider).openSettings(),
                  child: Text(l10n.contactsOpenSettings),
                )
              : null,
        ),
      ];
    }
    final List<ContactMatchDto>? matches = _matches;
    if (matches == null) {
      return const <Widget>[];
    }
    return <Widget>[
      Text(
        <String>[
          if (_sent == 0) l10n.contactsEmpty else l10n.contactsCompared(_sent),
          if (_skipped > 0) l10n.contactsSkipped(_skipped),
          if (_capped) l10n.contactsCapped(contactHashLimit),
        ].join(' '),
        style: Theme.of(context).textTheme.bodySmall,
      ),
      const SizedBox(height: Insets.sm),
      if (_sent > 0 && matches.isEmpty)
        NoticeBanner(title: l10n.contactsNone, message: l10n.contactsNoneBody)
      else
        for (final ContactMatchDto m in matches) _MatchCard(match: m),
      if (_sent > 0) ...<Widget>[
        const SizedBox(height: Insets.xs),
        Text(
          l10n.contactsNotTold,
          style: Theme.of(context).textTheme.bodySmall,
        ),
      ],
    ];
  }
}

class _Bullet extends StatelessWidget {
  const _Bullet(this.text);

  final String text;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.only(bottom: Insets.xs),
    child: Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        const Text('• '),
        Expanded(child: Text(text)),
      ],
    ),
  );
}

/// Someone found among the contacts, with the action that fits how you relate.
class _MatchCard extends ConsumerWidget {
  const _MatchCard({required this.match});

  final ContactMatchDto match;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final PublicProfileConnection connection = PublicProfileConnection.fromJson(
      match.connection.json,
    );
    final PersonView person = PersonView(
      userId: match.userId,
      displayName: match.displayName,
      username: match.username,
      bio: match.bio,
      connection: connection,
      muted: match.muted,
      blockedByMe: match.blockedByMe,
    );
    final String matchedBy = match.matchedBy == ContactMatchDtoMatchedBy.phone
        ? l10n.contactsMatchedByPhone
        : l10n.contactsMatchedByEmail;
    return Card(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          PersonTile(
            person: person,
            subtitle: <String>[
              ?connectionLabel(l10n, connection),
              matchedBy,
            ].join(' · '),
            onTap: () => showPersonActions(context, ref, person),
          ),
          if (connection == PublicProfileConnection.none ||
              connection == PublicProfileConnection.requestReceived)
            Padding(
              padding: const EdgeInsets.all(Insets.sm),
              child: SubmitButton(
                label: connection == PublicProfileConnection.requestReceived
                    ? l10n.friendRequestAcceptTheirs
                    : l10n.friendRequestSend,
                icon: Icons.person_add_alt_1_outlined,
                onPressed: () => sendFriendRequest(context, ref, person),
              ),
            ),
        ],
      ),
    );
  }
}
