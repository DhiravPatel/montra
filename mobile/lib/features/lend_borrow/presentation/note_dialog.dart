import 'package:flutter/material.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';

/// Asks for a short text (a reason or a private note). Returns the trimmed
/// text (possibly empty), or null when cancelled.
Future<String?> showTextDialog(
  BuildContext context, {
  required String title,
  required String label,
  required String confirmLabel,
  String? body,
  String initial = '',
  int maxLength = 500,
  bool multiline = false,
  bool destructive = false,
}) => showDialog<String>(
  context: context,
  builder: (BuildContext dialogContext) => _TextDialog(
    title: title,
    label: label,
    confirmLabel: confirmLabel,
    body: body,
    initial: initial,
    maxLength: maxLength,
    multiline: multiline,
    destructive: destructive,
  ),
);

class _TextDialog extends StatefulWidget {
  const _TextDialog({
    required this.title,
    required this.label,
    required this.confirmLabel,
    required this.body,
    required this.initial,
    required this.maxLength,
    required this.multiline,
    required this.destructive,
  });

  final String title;
  final String label;
  final String confirmLabel;
  final String? body;
  final String initial;
  final int maxLength;
  final bool multiline;
  final bool destructive;

  @override
  State<_TextDialog> createState() => _TextDialogState();
}

class _TextDialogState extends State<_TextDialog> {
  late final TextEditingController _text = TextEditingController(
    text: widget.initial,
  );

  @override
  void dispose() {
    _text.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final ColorScheme scheme = Theme.of(context).colorScheme;
    return AlertDialog(
      title: Text(widget.title),
      scrollable: true,
      content: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          if (widget.body case final String body) ...<Widget>[
            Text(body),
            const SizedBox(height: Insets.md),
          ],
          TextField(
            controller: _text,
            autofocus: true,
            maxLength: widget.maxLength,
            minLines: widget.multiline ? 3 : 1,
            maxLines: widget.multiline ? 8 : 3,
            decoration: InputDecoration(labelText: widget.label),
          ),
        ],
      ),
      actions: <Widget>[
        TextButton(
          onPressed: () => Navigator.of(context).pop(),
          child: Text(context.l10n.actionCancel),
        ),
        FilledButton(
          style: widget.destructive
              ? FilledButton.styleFrom(
                  backgroundColor: scheme.error,
                  foregroundColor: scheme.onError,
                )
              : null,
          onPressed: () => Navigator.of(context).pop(_text.text.trim()),
          child: Text(widget.confirmLabel),
        ),
      ],
    );
  }
}
