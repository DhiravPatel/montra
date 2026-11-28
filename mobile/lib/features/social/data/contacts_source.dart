import 'package:flutter_contacts/flutter_contacts.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/features/social/domain/contact_hashing.dart';

/// Outcome of asking for the contacts permission.
enum ContactsAccess {
  /// The address book may be read.
  granted,

  /// The person refused (or iOS limited access to nothing usable).
  denied,

  /// Refused for good: only the system settings can change it.
  permanentlyDenied,
}

/// Read-only access to the device address book for contact discovery
/// (FRND-003). The permission is requested only when the person, having
/// given the contacts_discovery consent, taps Find; names, emails and
/// numbers are read into memory, normalized and hashed on the device, and
/// only the hashes leave it. Nothing is cached or written.
abstract interface class ContactsSource {
  /// Asks for read-only access (shows the system prompt the first time).
  Future<ContactsAccess> requestAccess();

  /// Reads every email address and phone number in the address book,
  /// normalized for [region] (the account country) and de-duplicated.
  /// Returns the contacts and how many raw values could not be read.
  Future<({List<NormalizedContact> contacts, int skipped})> read(
    String? region,
  );

  /// Opens the system settings page where the permission can be changed.
  Future<void> openSettings();
}

/// [ContactsSource] over `flutter_contacts` (MIT), read-only.
final class DeviceContactsSource implements ContactsSource {
  /// Creates the source.
  const DeviceContactsSource();

  @override
  Future<ContactsAccess> requestAccess() async {
    final PermissionStatus status = await FlutterContacts.permissions.request(
      PermissionType.read,
    );
    return switch (status) {
      PermissionStatus.granted ||
      PermissionStatus.limited => ContactsAccess.granted,
      PermissionStatus.denied => ContactsAccess.denied,
      _ => ContactsAccess.permanentlyDenied,
    };
  }

  @override
  Future<({List<NormalizedContact> contacts, int skipped})> read(
    String? region,
  ) async {
    // Phones and emails only: no names, photos or addresses are requested.
    final List<Contact> all = await FlutterContacts.getAll(
      properties: <ContactProperty>{
        ContactProperty.phone,
        ContactProperty.email,
      },
    );
    final List<NormalizedContact> out = <NormalizedContact>[];
    int skipped = 0;
    for (final Contact contact in all) {
      for (final Email email in contact.emails) {
        final String? value = normalizeEmail(email.address);
        if (value == null) {
          skipped++;
        } else {
          out.add(NormalizedContact(ContactKind.email, value));
        }
      }
      for (final Phone phone in contact.phones) {
        final String? value = normalizePhone(phone.number, region);
        if (value == null) {
          skipped++;
        } else {
          out.add(NormalizedContact(ContactKind.phone, value));
        }
      }
    }
    return (contacts: dedupeContacts(out), skipped: skipped);
  }

  @override
  Future<void> openSettings() => FlutterContacts.permissions.openSettings();
}

/// The address book. Overridden in tests (no plugin there).
final Provider<ContactsSource> contactsSourceProvider =
    Provider<ContactsSource>((Ref ref) => const DeviceContactsSource());
