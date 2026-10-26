import 'dart:convert';
// ignore: deprecated_member_use
import 'dart:html' as html;

class SessionStorage {
  static const _key = 'hemophilia_care.session';

  Future<Map<String, dynamic>?> read() async {
    final raw = html.window.localStorage[_key];
    if (raw == null || raw.isEmpty) return null;
    try {
      final decoded = jsonDecode(raw);
      return decoded is Map ? Map<String, dynamic>.from(decoded) : null;
    } on FormatException {
      await clear();
      return null;
    }
  }

  Future<void> write(Map<String, dynamic> value) async {
    html.window.localStorage[_key] = jsonEncode(value);
    final rawProfile = value['profile'];
    final profile = rawProfile is Map
        ? Map<String, dynamic>.from(rawProfile)
        : <String, dynamic>{};
    // Same-origin progressive migration bridge for the legacy PHP pages.
    // Credentials remain in dedicated keys and never enter a URL.
    profile.removeWhere((key, _) => <String>{
          'token',
          'access_token',
          'authToken',
          'expires_at',
          'expiresAt',
          'expiry',
          'sessionExpire',
        }.contains(key));
    profile['id'] ??= value['userId'];
    if ((profile['phone'] ?? '').toString().trim().isEmpty &&
        (profile['username'] ?? '').toString().trim().isNotEmpty) {
      profile['phone'] = profile['username'];
    }
    html.window.localStorage['currentUser'] = jsonEncode(profile);
    html.window.localStorage['loginType'] = '${value['role'] ?? 'patient'}';
    html.window.localStorage['loginTime'] =
        DateTime.now().millisecondsSinceEpoch.toString();
    final expiry = _expiryMillis(value['expires_at'] ?? value['expiresAt']);
    if (expiry != null) {
      html.window.localStorage['sessionExpire'] = expiry.toString();
    } else {
      html.window.localStorage.remove('sessionExpire');
    }
    final token = '${value['token'] ?? ''}'.trim();
    if (token.isEmpty) {
      html.window.localStorage.remove('authToken');
      html.window.localStorage.remove('token');
    } else {
      html.window.localStorage['authToken'] = token;
      html.window.localStorage['token'] = token;
    }
  }

  Future<void> clear() async {
    html.window.localStorage.remove(_key);
    for (final key in <String>[
      'currentUser',
      'loginType',
      'loginTime',
      'sessionExpire',
      'authToken',
      'token',
    ]) {
      html.window.localStorage.remove(key);
    }
  }

  int? _expiryMillis(dynamic value) {
    if (value is DateTime) return value.millisecondsSinceEpoch;
    if (value is num) {
      final number = value.toInt();
      return number.abs() < 100000000000 ? number * 1000 : number;
    }
    final parsed = DateTime.tryParse('$value');
    return parsed?.millisecondsSinceEpoch;
  }
}
