import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:intl/intl.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/widgets/amount_field.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/form_errors.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/tax_saver/application/tax_saver_providers.dart';
import 'package:montra_mobile/features/tax_saver/data/tax_saver_api.dart';
import 'package:montra_mobile/features/tax_saver/domain/tax_saver_codes.dart';
import 'package:montra_mobile/features/tax_saver/domain/tax_saver_display.dart';
import 'package:montra_mobile/features/tax_saver/presentation/tax_documents_screen.dart';
import 'package:montra_mobile/features/tax_saver/presentation/tax_saver_widgets.dart';

/// JSON member -> form field, for server errors.
const Map<String, String> _fieldMap = <String, String>{
  'tenant_name': 'tenant',
  'landlord_name': 'landlord',
  'property_label': 'property',
  'monthly_rent': 'rent',
  'from_month': 'from',
  'to_month': 'to',
  'frequency': 'frequency',
};

/// The months of a financial year as `YYYY-MM`, April first.
List<String> taxYearMonths(int startYear) => <String>[
  for (int i = 0; i < 12; i++)
    () {
      final DateTime d = DateTime(startYear, 4 + i);
      return '${d.year}-${d.month.toString().padLeft(2, '0')}';
    }(),
];

/// Generates a PDF of rent receipts for a period of the year: tenant,
/// landlord, a property label, the monthly rent and one receipt per month
/// or quarter. Each receipt prints a blank "Landlord PAN" line to fill in
/// by hand: Montra never asks for or stores a PAN. Rent is tracked only;
/// no exemption is computed.
class TaxRentReceiptsScreen extends ConsumerWidget {
  /// Creates the screen.
  const TaxRentReceiptsScreen({required this.year, super.key});

  /// The financial year's start year.
  final int year;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<TaxYearOverview> overview = ref.watch(
      taxYearProvider(year),
    );
    return Scaffold(
      appBar: AppBar(title: Text(l10n.taxRentTitle)),
      body: TaxAsyncView<TaxYearOverview>(
        value: overview,
        onRetry: () => ref.invalidate(taxYearProvider(year)),
        loadingLabel: l10n.taxLoading,
        data: (TaxYearOverview o) => _RentForm(year: year, limits: o.limits),
      ),
    );
  }
}

class _RentForm extends ConsumerStatefulWidget {
  const _RentForm({required this.year, required this.limits});

  final int year;
  final TaxLimitsInfo limits;

  @override
  ConsumerState<_RentForm> createState() => _RentFormState();
}

class _RentFormState extends ConsumerState<_RentForm> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  final TextEditingController _tenant = TextEditingController();
  final TextEditingController _landlord = TextEditingController();
  final TextEditingController _property = TextEditingController();
  final TextEditingController _rent = TextEditingController();
  late final List<String> _months = taxYearMonths(widget.year);
  late String _from = _months.first;
  late String _to = _months.last;
  TaxRentReceiptsInputFrequency _frequency =
      TaxRentReceiptsInputFrequency.monthly;
  ServerFormErrors _errors = ServerFormErrors.none;
  String? _key;
  TaxDocument? _created;

  @override
  void dispose() {
    _tenant.dispose();
    _landlord.dispose();
    _property.dispose();
    _rent.dispose();
    super.dispose();
  }

  String? _required(String? v) =>
      (v ?? '').trim().isEmpty ? context.l10n.validationRequired : null;

  Future<void> _generate() async {
    final AppLocalizations l10n = context.l10n;
    setState(() => _errors = ServerFormErrors.none);
    if (!(_form.currentState?.validate() ?? false)) {
      return;
    }
    if (_to.compareTo(_from) < 0) {
      setState(
        () => _errors = ServerFormErrors(
          fields: <String, String>{'to': l10n.taxMonthOrder},
        ),
      );
      return;
    }
    final String? rent = readAmount(
      context,
      ref,
      _rent.text,
      currency: taxCurrency,
    ).value;
    if (rent == null) {
      return;
    }
    final TaxRentReceiptsInput input = TaxRentReceiptsInput(
      tenantName: _tenant.text.trim(),
      landlordName: _landlord.text.trim(),
      propertyLabel: _property.text.trim(),
      monthlyRent: rent,
      fromMonth: _from,
      toMonth: _to,
      frequency: _frequency,
    );
    final String key = _key ??= Idempotency.generateKey();
    try {
      final TaxDocument doc = await ref
          .read(taxSaverApiProvider)
          .rentReceipts(widget.year, input, key: key);
      _key = null;
      ref.read(taxSaverRevisionProvider.notifier).bump();
      if (mounted) {
        setState(() => _created = doc);
        showSnack(context, l10n.taxRentCreated);
      }
    } on Object catch (e) {
      if (mounted) {
        setState(() => _errors = taxFormErrors(l10n, e, fieldMap: _fieldMap));
      }
    }
  }

  String _monthLabel(String month, String locale) {
    final List<String> parts = month.split('-');
    return DateFormat.yMMMM(locale)
        .format(DateTime(int.parse(parts[0]), int.parse(parts[1])));
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = Localizations.localeOf(context).toString();
    final TaxDocument? created = _created;
    final String? general = _errors.general;
    return Form(
      key: _form,
      child: ListView(
        padding: const EdgeInsets.only(bottom: Insets.xl),
        children: <Widget>[
          TaxLimitsHeader(limits: widget.limits),
          Padding(
            padding: const EdgeInsets.all(Insets.md),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: <Widget>[
                Text(l10n.taxRentIntro),
                const SizedBox(height: Insets.sm),
                Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: <Widget>[
                    const ExcludeSemantics(
                      child: Icon(Icons.badge_outlined, size: 20),
                    ),
                    const SizedBox(width: Insets.sm),
                    Expanded(
                      child: Text(
                        l10n.taxRentPanNote,
                        style: theme.textTheme.bodyMedium,
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: Insets.md),
                if (general != null)
                  Padding(
                    padding: const EdgeInsets.only(bottom: Insets.sm),
                    child: NoticeBanner(
                      message: general,
                      tone: NoticeTone.error,
                      requestId: _errors.requestId,
                    ),
                  ),
                TextFormField(
                  controller: _tenant,
                  maxLength: 120,
                  decoration: InputDecoration(
                    labelText: l10n.taxFieldTenant,
                    errorText: _errors['tenant'],
                  ),
                  validator: _required,
                ),
                TextFormField(
                  controller: _landlord,
                  maxLength: 120,
                  decoration: InputDecoration(
                    labelText: l10n.taxFieldLandlord,
                    errorText: _errors['landlord'],
                  ),
                  validator: _required,
                ),
                TextFormField(
                  controller: _property,
                  maxLength: 200,
                  decoration: InputDecoration(
                    labelText: l10n.taxFieldProperty,
                    helperText: l10n.taxFieldPropertyHint,
                    helperMaxLines: 3,
                    errorText: _errors['property'],
                  ),
                  validator: _required,
                ),
                AmountField(
                  controller: _rent,
                  label: l10n.taxFieldMonthlyRent,
                  currency: taxCurrency,
                  errorText: _errors['rent'],
                ),
                const SizedBox(height: Insets.sm),
                DropdownButtonFormField<String>(
                  initialValue: _from,
                  isExpanded: true,
                  decoration: InputDecoration(
                    labelText: l10n.taxFieldFromMonth,
                    errorText: _errors['from'],
                  ),
                  items: <DropdownMenuItem<String>>[
                    for (final String m in _months)
                      DropdownMenuItem<String>(
                        value: m,
                        child: Text(_monthLabel(m, locale)),
                      ),
                  ],
                  onChanged: (String? v) => setState(() => _from = v ?? _from),
                ),
                const SizedBox(height: Insets.sm),
                DropdownButtonFormField<String>(
                  initialValue: _to,
                  isExpanded: true,
                  decoration: InputDecoration(
                    labelText: l10n.taxFieldToMonth,
                    errorText: _errors['to'],
                  ),
                  items: <DropdownMenuItem<String>>[
                    for (final String m in _months)
                      DropdownMenuItem<String>(
                        value: m,
                        child: Text(_monthLabel(m, locale)),
                      ),
                  ],
                  onChanged: (String? v) => setState(() => _to = v ?? _to),
                ),
                const SizedBox(height: Insets.sm),
                Text(l10n.taxFieldFrequency, style: theme.textTheme.bodyMedium),
                Wrap(
                  spacing: Insets.sm,
                  children: <Widget>[
                    ChoiceChip(
                      label: Text(l10n.taxFrequencyMonthly),
                      selected:
                          _frequency == TaxRentReceiptsInputFrequency.monthly,
                      onSelected: (_) => setState(
                        () =>
                            _frequency = TaxRentReceiptsInputFrequency.monthly,
                      ),
                    ),
                    ChoiceChip(
                      label: Text(l10n.taxFrequencyQuarterly),
                      selected:
                          _frequency == TaxRentReceiptsInputFrequency.quarterly,
                      onSelected: (_) => setState(
                        () => _frequency =
                            TaxRentReceiptsInputFrequency.quarterly,
                      ),
                    ),
                  ],
                ),
                if (_errors['frequency'] != null)
                  Text(
                    _errors['frequency']!,
                    style: TextStyle(color: theme.colorScheme.error),
                  ),
                const SizedBox(height: Insets.md),
                SubmitButton(
                  label: l10n.taxRentGenerate,
                  icon: Icons.picture_as_pdf_outlined,
                  onPressed: _generate,
                ),
              ],
            ),
          ),
          if (created != null)
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: Insets.sm),
              child: Semantics(
                liveRegion: true,
                child: SectionCard(
                  title: l10n.taxRentCreated,
                  children: <Widget>[TaxDocumentTile(document: created)],
                ),
              ),
            ),
        ],
      ),
    );
  }
}
