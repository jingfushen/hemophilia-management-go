import 'package:flutter/material.dart';

import 'core/app_controller.dart';
import 'core/app_theme.dart';
import 'features/admin/admin_shell_page.dart';
import 'features/auth/auth_pages.dart';
import 'features/calculators/calculators_page.dart';
import 'features/doctor/doctor_shell_page.dart';
import 'features/landing/landing_page.dart';
import 'features/patient/patient_shell_page.dart';

class HemophiliaApp extends StatelessWidget {
  const HemophiliaApp({super.key, required this.controller});

  final AppController controller;

  @override
  Widget build(BuildContext context) => AppScope(
        controller: controller,
        child: MaterialApp(
          title: '血友病综合医疗服务',
          debugShowCheckedModeBanner: false,
          theme: AppTheme.light,
          initialRoute: '/',
          onGenerateInitialRoutes: _initialRoutes,
          onGenerateRoute: _route,
          onUnknownRoute: (settings) => MaterialPageRoute<void>(
            settings: settings,
            builder: (_) => const _NotFoundPage(),
          ),
        ),
      );

  /// Flutter's default initial-route builder creates every slash-delimited
  /// prefix before the browser's deep link. Those prefixes are not app pages
  /// (`/auth`, `/auth/patient`, etc.), so build exactly one route and let the
  /// normal route resolver apply hash normalisation and role guards to it.
  List<Route<dynamic>> _initialRoutes(String initialRoute) {
    final route = _route(RouteSettings(name: _normalise(initialRoute)));
    return <Route<dynamic>>[route ?? _page('/', const _NotFoundPage())];
  }

  Route<dynamic>? _route(RouteSettings settings) {
    final path = _normalise(settings.name);
    final guardedRole = _guardedRole(path);
    if (guardedRole != null) {
      if (!controller.isAuthenticated) {
        final loginPath = switch (guardedRole) {
          'patient' => '/auth/patient/login',
          'doctor' => '/auth/doctor/login',
          _ => '/auth/admin/login',
        };
        return _page(loginPath, _loginPage(guardedRole));
      }
      if (!controller.canAccess(guardedRole))
        return _page('/forbidden', const _ForbiddenPage());
    }

    switch (path) {
      case '/':
        return _page(path, const LandingPage());
      case '/auth/patient/login':
        return _page(path, const PatientLoginPage());
      case '/auth/patient/register':
        return _page(path, const PatientRegisterPage());
      case '/auth/doctor/login':
        return _page(path, const DoctorLoginPage());
      case '/auth/admin/login':
        return _page(path, const AdminLoginPage());
      case '/patient':
        return _page(path, PatientShellPage());
      case '/doctor':
        return _page(path, DoctorShellPage());
      case '/admin':
        return _page(path, AdminShellPage());
      case '/calculators':
        return _page(path, CalculatorsPage());
      case '/forbidden':
        return _page(path, const _ForbiddenPage());
      default:
        return _page(path, const _NotFoundPage());
    }
  }

  String _normalise(String? raw) {
    var path = (raw == null || raw.isEmpty) ? '/' : raw;
    final hash = path.indexOf('#');
    if (hash >= 0 && hash + 1 < path.length) path = path.substring(hash + 1);
    final query = path.indexOf('?');
    if (query >= 0) path = path.substring(0, query);
    if (!path.startsWith('/')) path = '/$path';
    if (path.length > 1 && path.endsWith('/'))
      path = path.substring(0, path.length - 1);
    return path;
  }

  String? _guardedRole(String path) {
    if (path == '/patient' || path.startsWith('/patient/')) return 'patient';
    if (path == '/doctor' || path.startsWith('/doctor/')) return 'doctor';
    if (path == '/admin' || path.startsWith('/admin/')) return 'admin';
    return null;
  }

  Widget _loginPage(String role) => switch (role) {
        'patient' => const PatientLoginPage(),
        'doctor' => const DoctorLoginPage(),
        _ => const AdminLoginPage(),
      };

  MaterialPageRoute<dynamic> _page(String name, Widget child) =>
      MaterialPageRoute<dynamic>(
          settings: RouteSettings(name: name), builder: (_) => child);
}

class _ForbiddenPage extends StatelessWidget {
  const _ForbiddenPage();
  @override
  Widget build(BuildContext context) => Scaffold(
      appBar: AppBar(title: const Text('没有访问权限')),
      body: const Center(child: Text('当前账号无权访问此页面')));
}

class _NotFoundPage extends StatelessWidget {
  const _NotFoundPage();
  @override
  Widget build(BuildContext context) => Scaffold(
      appBar: AppBar(title: const Text('页面不存在')),
      body: Center(
          child: OutlinedButton(
              onPressed: () =>
                  Navigator.pushNamedAndRemoveUntil(context, '/', (_) => false),
              child: const Text('返回首页'))));
}
