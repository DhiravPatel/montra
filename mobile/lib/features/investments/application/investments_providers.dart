import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart' show FutureProviderFamily;
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/finance/finance_refresh.dart';
import 'package:montra_mobile/features/investments/data/investments_api.dart';

/// Bumped after every Investments write so the portfolio, holdings, net
/// worth and the Home card are read again. Starts over for each user.
final NotifierProvider<InvestmentsRevision, int> investmentsRevisionProvider =
    NotifierProvider<InvestmentsRevision, int>(InvestmentsRevision.new);

/// See [investmentsRevisionProvider].
class InvestmentsRevision extends Notifier<int> {
  @override
  int build() {
    ref.watch(currentUserIdProvider);
    return 0;
  }

  /// Marks Investments data as stale.
  void bump() => state++;
}

/// The portfolio overview (`''` = no converted total).
final FutureProviderFamily<Portfolio, String> portfolioProvider = FutureProvider
    .autoDispose
    .family<Portfolio, String>((Ref ref, String display) {
      ref.watch(investmentsRevisionProvider);
      return ref
          .read(investmentsApiProvider)
          .portfolio(displayCurrency: display.isEmpty ? null : display);
    });

/// One holding's detail.
final FutureProviderFamily<HoldingDetailDto, String> holdingProvider =
    FutureProvider.autoDispose.family<HoldingDetailDto, String>((
      Ref ref,
      String id,
    ) {
      ref.watch(investmentsRevisionProvider);
      return ref.read(investmentsApiProvider).get(id);
    });

/// A SIP's or RD's due installments with matching transactions.
final FutureProviderFamily<InvestmentSipSuggestions, String> sipProvider =
    FutureProvider.autoDispose.family<InvestmentSipSuggestions, String>((
      Ref ref,
      String id,
    ) {
      ref.watch(investmentsRevisionProvider);
      return ref.read(investmentsApiProvider).sip(id);
    });

/// What a recorded flow could be backed by: the holding, the flow kind,
/// the exact amount (a plain decimal) and the date (`YYYY-MM-DD`).
typedef LinkCandidatesQuery = ({
  String holdingId,
  String kind,
  String amount,
  String date,
});

/// Your transactions a hand-recorded flow can link to (same amount and
/// currency, the direction the kind needs).
final FutureProviderFamily<List<InvestmentLinkCandidate>, LinkCandidatesQuery>
investmentLinkCandidatesProvider = FutureProvider.autoDispose
    .family<List<InvestmentLinkCandidate>, LinkCandidatesQuery>((
      Ref ref,
      LinkCandidatesQuery q,
    ) {
      ref.watch(investmentsRevisionProvider);
      return ref
          .read(investmentsApiProvider)
          .candidates(
            q.holdingId,
            kind: q.kind,
            amount: q.amount,
            date: q.date,
          );
    });

/// The Investments settings.
final FutureProvider<InvestmentSettings> investmentSettingsProvider =
    FutureProvider.autoDispose<InvestmentSettings>((Ref ref) {
      ref.watch(investmentsRevisionProvider);
      return ref.read(investmentsApiProvider).settings();
    });

/// A net-worth timeline request: the number of days and the converted
/// total's currency (`''` = none).
typedef NetWorthQuery = ({int days, String display});

/// The net-worth timeline for [NetWorthQuery].
final FutureProviderFamily<NetWorthTimeline, NetWorthQuery> netWorthProvider =
    FutureProvider.autoDispose.family<NetWorthTimeline, NetWorthQuery>((
      Ref ref,
      NetWorthQuery q,
    ) {
      ref.watch(investmentsRevisionProvider);
      ref.watch(financeRevisionProvider);
      return ref
          .read(investmentsApiProvider)
          .netWorth(
            days: q.days,
            displayCurrency: q.display.isEmpty ? null : q.display,
          );
    });

/// A breakdown request: the date (`''` = today, live) and the converted
/// total's currency (`''` = none).
typedef NetWorthDateQuery = ({String date, String display});

/// One date's breakdown.
final FutureProviderFamily<NetWorthBreakdown, NetWorthDateQuery>
netWorthBreakdownProvider = FutureProvider.autoDispose
    .family<NetWorthBreakdown, NetWorthDateQuery>((
      Ref ref,
      NetWorthDateQuery q,
    ) {
      ref.watch(investmentsRevisionProvider);
      ref.watch(financeRevisionProvider);
      return ref
          .read(investmentsApiProvider)
          .breakdown(
            date: q.date.isEmpty ? null : q.date,
            displayCurrency: q.display.isEmpty ? null : q.display,
          );
    });
