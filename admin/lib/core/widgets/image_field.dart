import 'package:flutter/material.dart';

import '../l10n/locale_cubit.dart';
import 'common.dart';

/// Chobir key field er chehara: chobi, upload, muche fela (11.8 item 7). Button er Key `upload.<path>`.
class ImagePickField extends StatelessWidget {
  final String path;
  final String label;
  final String? imageKey;
  final String? error;

  /// null = bondho. [onRemove] na dile muche felar button nai.
  final VoidCallback? onUpload, onRemove;
  final bool removable;
  const ImagePickField({
    super.key,
    required this.path,
    required this.label,
    required this.imageKey,
    required this.onUpload,
    this.onRemove,
    this.removable = true,
    this.error,
  });

  @override
  Widget build(BuildContext context) {
    final key = imageKey;
    return Padding(
      padding: const EdgeInsets.only(bottom: 12),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(label),
          if (key != null)
            SizedBox.square(dimension: 96, child: StorageImage(key)),
          Wrap(
            spacing: 8,
            children: [
              OutlinedButton.icon(
                key: Key('upload.$path'),
                onPressed: onUpload,
                icon: const Icon(Icons.upload),
                label: Text(context.t('admin.image.upload')),
              ),
              if (key != null && removable)
                TextButton(
                  key: Key('upload.$path.remove'),
                  onPressed: onRemove,
                  child: Text(context.t('admin.delete')),
                ),
            ],
          ),
          Text(
            context.t('admin.upload.hint'),
            style: Theme.of(context).textTheme.bodySmall,
          ),
          if (error != null) ErrorLine(error!),
        ],
      ),
    );
  }
}
