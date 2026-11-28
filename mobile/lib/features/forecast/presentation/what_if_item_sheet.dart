import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/amount_input.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/amount_field.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/features/forecast/application/forecast_providers.dart';

/// Opens the form for a hypothetical what-if item. It only changes the
/// in-memory what-if: nothing is saved.
Future<void> showWhatIfItemSheet(BuildContext context, CashForecast forecast) =>
    showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      showDragHandle: true,
      builder: (BuildContext context) => Padding(
        padding: EdgeInsets.only(
          bottom: MediaQuery.viewInsetsOf(context).bottom,
        ),
        child: WhatIfItemForm(forecast: forecast),
      ),
    );

/// The hypothetical item form: label, in or out, account, amount and a
/// date inside the forecast.
class WhatIfItemForm extends ConsumerStatefulWidget {
  /// Creates the form.
  const WhatIfItemForm({required this.forecast, super.key});

  /// The forecast the item is added to (accounts and dates).
  final CashForecast forecast;

  @override
  ConsumerState<WhatIfItemForm> createState() => _WhatIfItemFormState();
}

class _WhatIfItemFormState extends ConsumerState<WhatIfItemForm> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  final TextEditingController _label = TextEditingController();
  final TextEditingController _amount = TextEditingController();
  CashForecastWhatIfItemDirection _direction =
      CashForecastWhatIfItemDirection.out;
  String? _account;
  String? _date;
  String? _accountError;
  String? _dateError;

  @override
  void dispose() {
    _label.dispose();
    _amount.dispose();
    super.dispose();
  }

  CashForecastAccount? get _selected {
    for (final CashForecastAccount a in widget.forecast.accounts) {
      if (a.accountId == _account) {
        return a;
      }
    }
    return null;
  }

  void _submit() {
    final AppLocalizations l10n = context.l10n;
    setState(() {
      _accountError = _account == null ? l10n.forecastChooseAccount : null;
      _dateError = _date == null ? l10n.forecastChooseDate : null;
    });
    final bool valid = _form.currentState?.validate() ?? false;
    if (!valid || _account == null || _date == null) {
      return;
    }
    final AmountParseResult amount = readAmount(
      context,
      ref,
      _amount.text,
      currency: _selected?.currency,
    );
    if (!amount.isValid) {
      return;
    }
    ref
        .read(forecastViewProvider.notifier)
        .addItem(
          CashForecastWhatIfItem(
            label: _label.text.trim(),
            date: _date!,
            direction: _direction,
            amount: amount.value!,
            accountId: _account!,
          ),
        );
    Navigator.of(context).pop();
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final CashForecast f = widget.forecast;
    return SingleChildScrollView(
      padding: const EdgeInsets.all(Insets.md),
      child: Form(
        key: _form,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: <Widget>[
            Text(
              l10n.forecastWhatIfAdd,
              style: Theme.of(context).textTheme.titleLarge,
            ),
            const SizedBox(height: Insets.xs),
            Text(l10n.forecastWhatIfSheetNote),
            const SizedBox(height: Insets.md),
            TextFormField(
              controller: _label,
              maxLength: CashForecastWhatIfItem.labelMaxLength,
              decoration: InputDecoration(labelText: l10n.forecastLabelField),
              validator: (String? v) =>
                  (v ?? '').trim().isEmpty ? l10n.fieldRequired : null,
            ),
            const SizedBox(height: Insets.sm),
            SegmentedButton<CashForecastWhatIfItemDirection>(
              showSelectedIcon: false,
              segments: <ButtonSegment<CashForecastWhatIfItemDirection>>[
                ButtonSegment<CashForecastWhatIfItemDirection>(
                  value: CashForecastWhatIfItemDirection.out,
                  label: Text(l10n.forecastDirectionOut),
                ),
                ButtonSegment<CashForecastWhatIfItemDirection>(
                  value: CashForecastWhatIfItemDirection.inValue,
                  label: Text(l10n.forecastDirectionIn),
                ),
              ],
              selected: <CashForecastWhatIfItemDirection>{_direction},
              onSelectionChanged: (Set<CashForecastWhatIfItemDirection> s) =>
                  setState(() => _direction = s.first),
            ),
            const SizedBox(height: Insets.md),
            DropdownButtonFormField<String>(
              initialValue: _account,
              isExpanded: true,
              decoration: InputDecoration(
                labelText: l10n.forecastAccountField,
                errorText: _accountError,
              ),
              items: <DropdownMenuItem<String>>[
                for (final CashForecastAccount a in f.accounts)
                  DropdownMenuItem<String>(
                    value: a.accountId,
                    child: Text('${a.name} · ${a.currency}'),
                  ),
              ],
              onChanged: (String? v) => setState(() {
                _account = v;
                _accountError = null;
              }),
            ),
            const SizedBox(height: Insets.md),
            AmountField(
              controller: _amount,
              label: l10n.forecastAmountField,
              currency: _selected?.currency,
            ),
            const SizedBox(height: Insets.md),
            DateSelectorField(
              label: l10n.forecastDateField,
              value: _date,
              errorText: _dateError,
              firstDate: LocalDates.parse(f.today),
              lastDate: LocalDates.parse(f.to),
              onChanged: (String? v) => setState(() {
                _date = v;
                _dateError = null;
              }),
            ),
            const SizedBox(height: Insets.lg),
            FilledButton(
              onPressed: _submit,
              child: Text(l10n.forecastWhatIfTry),
            ),
          ],
        ),
      ),
    );
  }
}
