// `dart run jaspr_cli:jaspr` shudhu ei package er folder theke chole; jaspr build cholte hoy website/ theke.
import 'dart:io';

// ignore: implementation_imports
import 'package:jaspr_cli/src/command_runner.dart';

Future<void> main(List<String> args) async {
  final code = await JasprCommandRunner().run(args) ?? 0;
  await Future.wait([stdout.flush(), stderr.flush()]);
  exit(code);
}
