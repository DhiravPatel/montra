import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/features/credit_cards/domain/credit_cards_display.dart';

/// A day of the month (1–31) for a card's statement day or due day. A day
/// past a shorter month's end means that month's last day.
class DayOfMonthField extends StatelessWidget {
  /// Creates the field.
  const DayOfMonthField({
    required this.label,
    required this.value,
    required this.onChanged,
    this.helper,
    this.errorText,
    super.key,
  });

  /// Field label.
  final String label;

  /// The chosen day, or null.
  final int? value;

  /// Called with the new day.
  final ValueChanged<int?> onChanged;

  /// Helper text.
  final String? helper;

  /// Error text.
  final String? errorText;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return DropdownButtonFormField<int>(
      initialValue: value,
      isExpanded: true,
      decoration: InputDecoration(
        labelText: label,
        helperText: helper,
        helperMaxLines: 3,
        errorText: errorText,
      ),
      items: <DropdownMenuItem<int>>[
        for (int d = 1; d <= 31; d++)
          DropdownMenuItem<int>(value: d, child: Text(l10n.cardsDayOfMonth(d))),
      ],
      onChanged: onChanged,
    );
  }
}

/// The last 4 digits of a card, as a label only: exactly 4 digits or
/// empty. The full number is never asked for or stored.
class Last4Field extends StatelessWidget {
  /// Creates the field.
  const Last4Field({required this.controller, this.errorText, super.key});

  /// Text controller.
  final TextEditingController controller;

  /// Server-side error.
  final String? errorText;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return TextFormField(
      controller: controller,
      keyboardType: TextInputType.number,
      maxLength: 4,
      autocorrect: false,
      enableSuggestions: false,
      inputFormatters: <TextInputFormatter>[
        FilteringTextInputFormatter.digitsOnly,
        LengthLimitingTextInputFormatter(4),
      ],
      decoration: InputDecoration(
        labelText: l10n.optionalLabel(l10n.cardsLast4Label),
        helperText: l10n.cardsLast4Help,
        helperMaxLines: 3,
        errorText: errorText,
      ),
      validator: (String? v) {
        final String text = (v ?? '').trim();
        return text.isEmpty || isLast4(text) ? null : l10n.cardsLast4Invalid;
      },
    );
  }
}
