import 'package:flutter/material.dart';

import 'app.dart';
import 'core/api_client.dart';
import 'core/app_controller.dart';

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  final controller = AppController(apiClient: ApiClient());
  await controller.restore();
  runApp(HemophiliaApp(controller: controller));
}
