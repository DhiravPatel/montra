import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/core/api/api_client.dart';
import 'package:montra_mobile/core/api/cursor_page.dart';
import 'package:montra_mobile/core/api/endpoints.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/auth/auth_controller.dart';

/// Typed calls for the `Cash Drawer` tag: counting a cash account by notes
/// and coins, resolving the difference, envelopes, the ATM and deposit
/// shortcuts, count reminders and the cash leak. Every create a retry could
/// duplicate carries an `Idempotency-Key` ([key]); editable records carry
/// their `version`.
class CashDrawerApi {
  /// Creates the API over [client].
  CashDrawerApi(this._client);

  final ApiClient _client;

  /// Counts fetched per page of the history.
  static const int countPageSize = 20;

  /// Cash transactions listed with their envelope.
  static const int transactionsLimit = 30;

  static Map<String, String> _id(String id) => <String, String>{'id': id};

  static Map<String, String> _idem(String key) => <String, String>{
    Idempotency.header: key,
  };

  /// `GET /cash-drawer`: every active cash account the user owns with its
  /// balance, last count and envelopes (the Home widget).
  Future<List<CashDrawerDto>> drawers() => _client.send(
    ApiEndpoints.cashDrawerList,
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeListCashDrawerDto(json).data,
  );

  /// `GET /cash-drawer/accounts/{id}`: one drawer (404 when the account is
  /// not the user's, `not_cash_account` when it is not cash).
  Future<CashDrawerDto> drawer(String accountId) => _client.send(
    ApiEndpoints.cashDrawerGet,
    pathParameters: _id(accountId),
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeCashDrawerDto(json).data,
  );

  /// `PATCH /cash-drawer/accounts/{id}/settings`: the count reminder.
  Future<CashDrawerDto> updateSettings(
    String accountId,
    CashDrawerSettingsPatch patch,
  ) => _client.send(
    ApiEndpoints.cashDrawerSettingsUpdate,
    pathParameters: _id(accountId),
    body: patch.toJson(),
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeCashDrawerDto(json).data,
  );

  /// `GET /cash-denominations?currency=`: the notes and coins of
  /// [currency] with the user's hidden and added ones.
  Future<CashDenominationSetDto> denominations(String currency) => _client.send(
    ApiEndpoints.cashDenominationsGet,
    query: <String, Object?>{'currency': currency},
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeCashDenominationSetDto(json).data,
  );

  /// `PUT /cash-denominations/{currency}`: hidden standard denominations
  /// and the user's own additions.
  Future<CashDenominationSetDto> saveDenominations(
    String currency,
    CashDenominationsInput input,
  ) => _client.send(
    ApiEndpoints.cashDenominationsUpdate,
    pathParameters: <String, String>{'currency': currency},
    body: input.toJson(),
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeCashDenominationSetDto(json).data,
  );

  /// `POST /cash-drawer/accounts/{id}/counts`: saves a count; the server
  /// compares it with the tracked balance (or one envelope's share).
  Future<CashCountDto> count(
    String accountId,
    CashCountInput input, {
    required String key,
  }) => _client.send(
    ApiEndpoints.cashCountsCreate,
    pathParameters: _id(accountId),
    body: input.toJson(),
    headers: _idem(key),
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeCashCountDto(json).data,
  );

  /// `GET /cash-drawer/accounts/{id}/counts`: one page of the count
  /// history, newest first.
  Future<CursorPage<CashCountDto>> counts(
    String accountId, {
    String? cursor,
    int limit = countPageSize,
  }) => _client.send(
    ApiEndpoints.cashCountsList,
    pathParameters: _id(accountId),
    query: <String, Object?>{'cursor': cursor, 'limit': limit},
    decode: (Map<String, Object?> json) {
      final EnvelopeListCashCountDto e = decodeEnvelopeListCashCountDto(json);
      return CursorPage<CashCountDto>(
        e.data,
        (e.meta.hasMore ?? false) ? e.meta.nextCursor : null,
      );
    },
  );

  /// `GET /cash-drawer/counts/{id}`.
  Future<CashCountDto> getCount(String countId) => _client.send(
    ApiEndpoints.cashCountsGet,
    pathParameters: _id(countId),
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeCashCountDto(json).data,
  );

  /// `POST /cash-drawer/counts/{id}/resolve`: records forgotten items and
  /// what happens to the rest (unexplained adjustment, or leave it).
  Future<CashCountDto> resolve(
    String countId,
    CashResolveInput input, {
    required String key,
  }) => _client.send(
    ApiEndpoints.cashCountsResolve,
    pathParameters: _id(countId),
    body: input.toJson(),
    headers: _idem(key),
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeCashCountDto(json).data,
  );

  /// `GET /cash-drawer/accounts/{id}/envelopes`: the active envelopes and
  /// Unassigned (together exactly the balance).
  Future<CashEnvelopeBoardDto> board(String accountId) => _client.send(
    ApiEndpoints.cashEnvelopesBoard,
    pathParameters: _id(accountId),
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeCashEnvelopeBoardDto(json).data,
  );

  /// `POST /cash-drawer/accounts/{id}/envelopes`.
  Future<CashEnvelopeDto> createEnvelope(
    String accountId,
    CashEnvelopeInput input, {
    required String key,
  }) => _client.send(
    ApiEndpoints.cashEnvelopesCreate,
    pathParameters: _id(accountId),
    body: input.toJson(),
    headers: _idem(key),
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeCashEnvelopeDto(json).data,
  );

  /// `PATCH /cash-drawer/envelopes/{id}` (needs the current `version`).
  Future<CashEnvelopeDto> updateEnvelope(
    String envelopeId,
    CashEnvelopePatch patch,
  ) => _client.send(
    ApiEndpoints.cashEnvelopesUpdate,
    pathParameters: _id(envelopeId),
    body: patch.toJson(),
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeCashEnvelopeDto(json).data,
  );

  /// `POST /cash-drawer/envelopes/{id}/archive?version=`: what it holds
  /// returns to Unassigned.
  Future<CashEnvelopeBoardDto> archiveEnvelope(
    String envelopeId, {
    required int version,
  }) => _client.send(
    ApiEndpoints.cashEnvelopesArchive,
    pathParameters: _id(envelopeId),
    query: <String, Object?>{'version': version},
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeCashEnvelopeBoardDto(json).data,
  );

  /// `POST /cash-drawer/accounts/{id}/envelopes/split`: sets every active
  /// envelope's share; the shares and Unassigned must add up to the
  /// balance exactly.
  Future<CashEnvelopeBoardDto> split(
    String accountId,
    CashSplitInput input, {
    required String key,
  }) => _client.send(
    ApiEndpoints.cashEnvelopesSplit,
    pathParameters: _id(accountId),
    body: input.toJson(),
    headers: _idem(key),
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeCashEnvelopeBoardDto(json).data,
  );

  /// `POST /cash-drawer/accounts/{id}/envelope-moves` (not a transaction).
  Future<CashEnvelopeBoardDto> move(
    String accountId,
    CashMoveInput input, {
    required String key,
  }) => _client.send(
    ApiEndpoints.cashEnvelopeMovesCreate,
    pathParameters: _id(accountId),
    body: input.toJson(),
    headers: _idem(key),
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeCashEnvelopeBoardDto(json).data,
  );

  /// `POST /cash-drawer/accounts/{id}/expenses`: a cash expense paid from
  /// an envelope (`envelope_would_go_negative` unless covered or allowed).
  Future<CashEnvelopeSpendDto> expense(
    String accountId,
    CashExpenseInput input, {
    required String key,
  }) => _client.send(
    ApiEndpoints.cashDrawerExpensesCreate,
    pathParameters: _id(accountId),
    body: input.toJson(),
    headers: _idem(key),
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeCashEnvelopeSpendDto(json).data,
  );

  /// `PUT /cash-drawer/transactions/{id}/envelope`: changes the envelope a
  /// cash transaction is paid from.
  Future<CashEnvelopeSpendDto> assignEnvelope(
    String transactionId,
    CashEnvelopeAssignInput input,
  ) => _client.send(
    ApiEndpoints.cashDrawerTransactionEnvelope,
    pathParameters: _id(transactionId),
    body: input.toJson(),
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeCashEnvelopeSpendDto(json).data,
  );

  /// `GET /cash-drawer/accounts/{id}/envelope-transactions`: the latest
  /// cash transactions with their envelope.
  Future<List<CashEnvelopeTransactionDto>> envelopeTransactions(
    String accountId, {
    int limit = transactionsLimit,
  }) => _client.send(
    ApiEndpoints.cashDrawerEnvelopeTransactions,
    pathParameters: _id(accountId),
    query: <String, Object?>{'limit': limit},
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeListCashEnvelopeTransactionDto(json).data,
  );

  /// `POST /cash-drawer/accounts/{id}/atm-withdrawals`: a transfer from a
  /// bank account into this cash (only the fee is spending).
  Future<TransferDto> withdraw(
    String accountId,
    CashWithdrawalInput input, {
    required String key,
  }) => _client.send(
    ApiEndpoints.cashDrawerWithdraw,
    pathParameters: _id(accountId),
    body: input.toJson(),
    headers: _idem(key),
    decode: (Map<String, Object?> json) => decodeEnvelopeTransferDto(json).data,
  );

  /// `POST /cash-drawer/accounts/{id}/deposits`: a transfer from this cash
  /// into a bank account.
  Future<TransferDto> deposit(
    String accountId,
    CashDepositInput input, {
    required String key,
  }) => _client.send(
    ApiEndpoints.cashDrawerDeposit,
    pathParameters: _id(accountId),
    body: input.toJson(),
    headers: _idem(key),
    decode: (Map<String, Object?> json) => decodeEnvelopeTransferDto(json).data,
  );

  /// `GET /cash-drawer/leak`: unexplained cash per month (of one account
  /// with [accountId]).
  Future<CashLeakReport> leak({String? accountId, int months = 6}) =>
      _client.send(
        ApiEndpoints.cashDrawerLeak,
        query: <String, Object?>{'months': months, 'account_id': accountId},
        decode: (Map<String, Object?> json) =>
            decodeEnvelopeCashLeakReport(json).data,
      );
}

/// Cash Drawer endpoints. Overridden in tests.
final Provider<CashDrawerApi> cashDrawerApiProvider = Provider<CashDrawerApi>(
  (Ref ref) => CashDrawerApi(ref.watch(apiClientProvider)),
);
