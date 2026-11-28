import 'package:montra_mobile/app/l10n/l10n.dart';

/// The name of a transaction Montra recorded for the person (Cash Drawer's
/// ATM withdrawal, cash deposit and ATM fee, and a count's unexplained
/// difference), from its wire `description_code`, in the interface
/// language. The server stores no English text for these (its
/// `description` holds only what the person typed), so screens show this
/// when there is no merchant or description. Null for no code or a code
/// this version does not know (the caller falls back to the type).
String? descriptionCodeLabel(AppLocalizations l10n, String? code) =>
    switch (code) {
      'atm_withdrawal' => l10n.txDescCodeAtmWithdrawal,
      'cash_deposit' => l10n.txDescCodeCashDeposit,
      'atm_fee' => l10n.txDescCodeAtmFee,
      'cash_count_unexplained' => l10n.txDescCodeCashCountUnexplained,
      _ => null,
    };
