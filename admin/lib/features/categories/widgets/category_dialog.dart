import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:shared/shared.dart';

import '../../../core/browser.dart';
import '../../../core/l10n/locale_cubit.dart';
import '../../../core/widgets/image_field.dart';
import '../bloc/categories_cubit.dart';

final _slug = RegExp(r'^[a-z0-9]+(-[a-z0-9]+)*$');

/// Category form (7.7): body ba null. Parent list e nije ar nijer child nai (cycle server o atkay).
Future<Map<String, Object?>?> showCategoryDialog(
  BuildContext context,
  List<AdminCategory> all,
  AdminCategory? cat,
  Future<String> Function(PickedFile) upload,
) => showDialog<Map<String, Object?>>(
  context: context,
  builder: (_) => _CategoryDialog(all, cat, upload),
);

class _CategoryDialog extends StatefulWidget {
  final List<AdminCategory> all;
  final AdminCategory? cat;
  final Future<String> Function(PickedFile) upload;
  const _CategoryDialog(this.all, this.cat, this.upload);

  @override
  State<_CategoryDialog> createState() => _CategoryDialogState();
}

class _CategoryDialogState extends State<_CategoryDialog> {
  final _form = GlobalKey<FormState>();
  late final _bn = TextEditingController(text: widget.cat?.name.values['bn']);
  late final _en = TextEditingController(text: widget.cat?.name.values['en']);
  late final _slugC = TextEditingController(text: widget.cat?.slug);
  late final _sort = TextEditingController(
    text: '${widget.cat?.sortOrder ?? 0}',
  );
  late int? _parent = widget.cat?.parentId;
  late var _active = widget.cat?.isActive ?? true;
  late String? _image = widget.cat?.imageKey;
  var _uploading = false;
  ApiError? _imageError;

  Future<void> _upload() async {
    final f = await context.read<Browser>().pickFile();
    if (f == null || !mounted) return;
    setState(() {
      _uploading = true;
      _imageError = null;
    });
    try {
      final key = await widget.upload(f);
      if (mounted) setState(() => _image = key);
    } on ApiError catch (e) {
      if (mounted) setState(() => _imageError = e);
    } finally {
      if (mounted) setState(() => _uploading = false);
    }
  }

  String? _imageErrorText(BuildContext context) {
    final e = _imageError;
    if (e == null) return null;
    // server `fields.file` e karon dey
    final reason = e.status == 413 ? 'too_large' : e.fields['file'];
    return reason == null
        ? context.errorText(e)
        : context.t('admin.field.$reason');
  }

  @override
  void dispose() {
    for (final c in [_bn, _en, _slugC, _sort]) {
      c.dispose();
    }
    super.dispose();
  }

  void _submit() {
    if (!_form.currentState!.validate()) return;
    Navigator.of(context).pop({
      'name': {'bn': _bn.text.trim(), 'en': _en.text.trim()},
      'slug': _slugC.text.trim(),
      'parent_id': _parent,
      'sort_order': parseCount(_sort.text),
      'is_active': _active,
      // na bodlale pathay na; null = muche fela
      if (_image != widget.cat?.imageKey) 'image_key': _image,
    });
  }

  @override
  Widget build(BuildContext context) {
    final req = context.t('admin.required');
    final badSlug = context.t('admin.slug_invalid');
    final badNumber = context.t('admin.number_invalid');
    final cat = widget.cat;
    final exclude = cat == null ? <int>{} : subtree(widget.all, cat.id);
    return AlertDialog(
      title: Text(
        context.t(cat == null ? 'admin.category.new' : 'admin.category.edit'),
      ),
      content: Form(
        key: _form,
        child: SingleChildScrollView(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              TextFormField(
                key: const Key('category.name_bn'),
                controller: _bn,
                decoration: InputDecoration(
                  labelText: context.t('admin.product.name_bn'),
                ),
                validator: (v) => (v ?? '').trim().isEmpty ? req : null,
              ),
              TextFormField(
                key: const Key('category.name_en'),
                controller: _en,
                decoration: InputDecoration(
                  labelText: context.t('admin.product.name_en'),
                ),
              ),
              TextFormField(
                key: const Key('category.slug'),
                controller: _slugC,
                decoration: InputDecoration(
                  labelText: context.t('admin.product.slug'),
                ),
                validator: (v) {
                  final t = (v ?? '').trim();
                  return t.length <= 80 && _slug.hasMatch(t) ? null : badSlug;
                },
              ),
              DropdownButtonFormField<int?>(
                key: const Key('category.parent'),
                isExpanded: true,
                initialValue: _parent,
                decoration: InputDecoration(
                  labelText: context.t('admin.category.parent'),
                ),
                items: [
                  DropdownMenuItem(
                    key: const Key('parent.none'),
                    child: Text(context.t('admin.none')),
                  ),
                  for (final (:category, :depth) in categoryTree(widget.all))
                    if (!exclude.contains(category.id))
                      DropdownMenuItem(
                        key: Key('parent.${category.id}'),
                        value: category.id,
                        child: Text(
                          '${'  ' * depth}${context.text(category.name)}',
                        ),
                      ),
                ],
                onChanged: (v) => _parent = v,
              ),
              TextFormField(
                key: const Key('category.sort'),
                controller: _sort,
                keyboardType: TextInputType.number,
                decoration: InputDecoration(
                  labelText: context.t('admin.sort_order'),
                ),
                validator: (v) {
                  final n = parseCount(v ?? '');
                  return n != null && n.abs() <= 2147483647 ? null : badNumber;
                },
              ),
              const SizedBox(height: 12),
              if (_uploading) const LinearProgressIndicator(),
              ImagePickField(
                path: 'image_key',
                label: context.t('admin.category.image'),
                imageKey: _image,
                error: _imageErrorText(context),
                onUpload: _uploading ? null : _upload,
                onRemove: _uploading
                    ? null
                    : () => setState(() => _image = null),
              ),
              SwitchListTile(
                key: const Key('category.active'),
                contentPadding: EdgeInsets.zero,
                title: Text(context.t('admin.active')),
                value: _active,
                onChanged: (v) => setState(() => _active = v),
              ),
            ],
          ),
        ),
      ),
      actions: [
        TextButton(
          onPressed: () => Navigator.of(context).pop(),
          child: Text(context.t('admin.close')),
        ),
        FilledButton(
          key: const Key('category.save'),
          // upload er majhe save korle chobi harato
          onPressed: _uploading ? null : _submit,
          child: Text(context.t('admin.save')),
        ),
      ],
    );
  }
}
