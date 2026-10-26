import 'package:flutter/widgets.dart';

import '../models/models.dart';
import 'api_client.dart';
import 'session_storage.dart';

class AppController extends ChangeNotifier {
  AppController({ApiClient? apiClient, SessionStorage? storage})
      : api = apiClient ?? ApiClient(),
        _storage = storage ?? SessionStorage() {
    api.configureSession(
      tokenProvider: () => _session?.token,
      onUnauthorized: clearSession,
    );
  }

  final ApiClient api;
  final SessionStorage _storage;
  AuthSession? _session;
  bool _ready = false;
  bool _isSaving = false;

  AuthSession? get session => _session;
  bool get isReady => _ready;
  bool get isAuthenticated => _session != null && !_session!.isExpired;
  bool get isSaving => _isSaving;
  String? get role => isAuthenticated ? _session!.role : null;

  static AppController of(BuildContext context) => AppScope.of(context);

  Patient? get patient => _profileAs(Patient.fromJson);
  Doctor? get doctor => _profileAs(Doctor.fromJson);

  Future<void> restore() async {
    try {
      final map = await _storage.read();
      if (map != null) {
        final restored = AuthSession.fromStorage(map);
        if (restored.token.isNotEmpty && !restored.isExpired) {
          _session = restored;
        } else {
          await _storage.clear();
        }
      }
    } on Object {
      // A malformed or unavailable browser store should never prevent the
      // public landing page from rendering.
      _session = null;
    } finally {
      _ready = true;
      notifyListeners();
    }
  }

  Future<void> setSession(AuthSession value) async {
    if (value.token.trim().isEmpty) {
      throw StateError('受保护会话缺少 token');
    }
    _isSaving = true;
    notifyListeners();
    try {
      _session = value;
      await _storage.write(value.toJson());
    } finally {
      _isSaving = false;
      notifyListeners();
    }
  }

  Future<void> clearSession() async {
    final hadSession = _session != null;
    _session = null;
    try {
      await _storage.clear();
    } finally {
      if (hadSession) notifyListeners();
    }
  }

  bool canAccess(String requiredRole) =>
      isAuthenticated &&
      _session!.role.toLowerCase() == requiredRole.toLowerCase();

  T? _profileAs<T>(T Function(Map<String, dynamic>) parser) {
    final current = _session;
    if (current == null || !isAuthenticated) return null;
    try {
      return parser(current.profile);
    } on Object {
      return null;
    }
  }

  @override
  void dispose() {
    api.close();
    super.dispose();
  }
}

class AppScope extends InheritedNotifier<AppController> {
  const AppScope(
      {super.key, required AppController controller, required super.child})
      : super(notifier: controller);

  static AppController of(BuildContext context) {
    final scope = context.dependOnInheritedWidgetOfExactType<AppScope>();
    assert(scope != null, 'AppScope must be placed above this widget');
    return scope!.notifier!;
  }
}
