import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:montra_mobile/core/finance/cash_count.dart';
import 'package:montra_mobile/core/widgets/denomination_counter.dart';

import '../../helpers/cash_drawer_fakes.dart';
import '../../helpers/test_app.dart';

const Denomination _n500 = Denomination(DenominationKind.note, '500.00');
const Denomination _n20 = Denomination(DenominationKind.note, '20.00');
const Denomination _c20 = Denomination(DenominationKind.coin, '20.00');

/// Holds the quantities like a screen does.
class _Harness extends StatefulWidget {
  const _Harness({required this.added, this.withAdd = true});

  final List<Denomination> added;
  final bool withAdd;

  @override
  State<_Harness> createState() => _HarnessState();
}

class _HarnessState extends State<_Harness> {
  final Map<String, int> quantities = <String, int>{};
  final List<Denomination> denominations = <Denomination>[_n500, _n20, _c20];

  @override
  Widget build(BuildContext context) => Scaffold(
    body: ListView(
      children: <Widget>[
        DenominationCounter(
          label: 'Count Wallet',
          currency: 'INR',
          exponent: 2,
          denominations: denominations,
          quantities: quantities,
          onQuantityChange: (Denomination d, int q) =>
              setState(() => quantities[d.key] = q),
          onAddDenomination: widget.withAdd
              ? (Denomination d) => setState(() {
                  widget.added.add(d);
                  denominations.add(d);
                })
              : null,
        ),
      ],
    ),
  );
}

void main() {
  late List<MethodCall> haptics;

  setUp(() {
    haptics = <MethodCall>[];
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
        .setMockMethodCallHandler(SystemChannels.platform, (MethodCall call) {
          if (call.method == 'HapticFeedback.vibrate') {
            haptics.add(call);
          }
          return null;
        });
  });

  tearDown(() {
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
        .setMockMethodCallHandler(SystemChannels.platform, null);
  });

  Future<List<Denomination>> pump(WidgetTester tester) async {
    final List<Denomination> added = <Denomination>[];
    await tester.pumpWidget(
      testApp(_Harness(added: added), overrides: cashSignedIn()),
    );
    await tester.pumpAndSettle();
    return added;
  }

  String total(WidgetTester tester) => tester
      .widget<Text>(find.byKey(const ValueKey<String>('counter-total')))
      .data!;

  testWidgets('+ and − change the quantity, subtotal and total, with haptics', (
    WidgetTester tester,
  ) async {
    await pump(tester);
    expect(total(tester), '₹0.00');
    // Nothing to take away yet.
    final IconButton less = tester.widget<IconButton>(
      find.widgetWithIcon(IconButton, Icons.remove).first,
    );
    expect(less.onPressed, isNull);

    for (final String button in <String>[
      'One more ₹500.00 note',
      'One more ₹500.00 note',
      'One more ₹20.00 coin',
    ]) {
      await tester.tap(find.byTooltip(button));
      await tester.pump();
    }
    expect(total(tester), '₹1,020.00');
    expect(find.text('₹1,000.00'), findsOneWidget); // ₹500 subtotal
    expect(find.text('2'), findsOneWidget);
    expect(haptics, hasLength(3));
    expect(haptics.first.arguments, 'HapticFeedbackType.selectionClick');

    await tester.tap(find.byTooltip('One fewer ₹500.00 note'));
    await tester.pump();
    expect(total(tester), '₹520.00');
  });

  testWidgets('a typed quantity counts, and clears to zero', (
    WidgetTester tester,
  ) async {
    await pump(tester);
    final Finder field = find.descendant(
      of: find.byKey(const ValueKey<String>('counter-note:20.00')),
      matching: find.byType(TextField),
    );
    await tester.enterText(field, '15');
    await tester.pump();
    expect(total(tester), '₹300.00');
    await tester.enterText(field, '');
    await tester.pump();
    expect(total(tester), '₹0.00');
    // Only digits are accepted.
    await tester.enterText(field, '7x');
    await tester.pump();
    expect(total(tester), '₹140.00');
    // + continues from the typed number.
    await tester.tap(find.byTooltip('One more ₹20.00 note'));
    await tester.pump();
    expect(total(tester), '₹160.00');
    expect(find.text('8'), findsOneWidget);
  });

  testWidgets('adds a denomination, refusing duplicates and bad values', (
    WidgetTester tester,
  ) async {
    final List<Denomination> added = await pump(tester);
    final Finder value = find.widgetWithText(TextField, 'Add a denomination');
    await tester.ensureVisible(find.text('Add'));

    await tester.enterText(value, 'abc');
    await tester.tap(find.text('Add'));
    await tester.pump();
    expect(
      find.text('Enter the value printed on the note or coin.'),
      findsOneWidget,
    );

    await tester.enterText(value, '500');
    await tester.tap(find.text('Add'));
    await tester.pump();
    expect(
      find.text('This denomination is already on the counter.'),
      findsOneWidget,
    );
    expect(added, isEmpty);

    await tester.enterText(value, '0.505');
    await tester.tap(find.text('Add'));
    await tester.pump();
    expect(added, isEmpty);

    // A coin of the same value as a listed note is a new denomination.
    await tester.tap(
      find.descendant(
        of: find.byType(SegmentedButton<DenominationKind>),
        matching: find.text('Coin'),
      ),
    );
    await tester.enterText(value, '500');
    await tester.tap(find.text('Add'));
    await tester.pumpAndSettle();
    expect(added, <Denomination>[
      const Denomination(DenominationKind.coin, '500.00'),
    ]);
    expect(find.text('Denomination added.'), findsOneWidget);
    expect(find.byTooltip('One more ₹500.00 coin'), findsOneWidget);
  });

  testWidgets('the total is a live region and every control is named', (
    WidgetTester tester,
  ) async {
    final SemanticsHandle semantics = tester.ensureSemantics();
    await pump(tester);
    await tester.tap(find.byTooltip('One more ₹500.00 note'));
    await tester.pump();

    final Finder totalNode = find.bySemanticsLabel(
      RegExp(r'^Total counted, ₹500\.00$'),
    );
    expect(totalNode, findsOneWidget);
    expect(
      tester.getSemantics(totalNode),
      matchesSemantics(label: 'Total counted, ₹500.00', isLiveRegion: true),
    );
    expect(
      find.bySemanticsLabel(RegExp('How many ₹500.00 notes')),
      findsOneWidget,
    );
    expect(find.bySemanticsLabel(RegExp('Subtotal ₹500.00')), findsOneWidget);
    expect(find.bySemanticsLabel('₹20.00 coin'), findsOneWidget);
    // Buttons are big enough to hit one-handed.
    final Size plus = tester.getSize(find.byTooltip('One more ₹500.00 note'));
    expect(plus.width, greaterThanOrEqualTo(48));
    expect(plus.height, greaterThanOrEqualTo(48));
    semantics.dispose();
  });

  testWidgets('without an add callback the form is hidden', (
    WidgetTester tester,
  ) async {
    await tester.pumpWidget(
      testApp(
        const _Harness(added: <Denomination>[], withAdd: false),
        overrides: cashSignedIn(),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.text('Add a denomination'), findsNothing);
  });
}
