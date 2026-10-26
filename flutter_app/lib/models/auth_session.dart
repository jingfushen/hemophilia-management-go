import 'model_utils.dart';

class AuthSession {
  const AuthSession({
    required this.token,
    required this.role,
    required this.userId,
    required this.expiresAt,
    this.profile = const <String, dynamic>{},
  });

  final String token;
  final String role;
  final int userId;
  final DateTime expiresAt;
  final Map<String, dynamic> profile;

  static const _credentialKeys = <String>{
    'token',
    'access_token',
    'authToken',
    'expires_at',
    'expiresAt',
    'expiry',
    'sessionExpire',
  };

  bool get isExpired => !expiresAt.isAfter(DateTime.now());
  String get displayName =>
      nullableString(profile['name']) ??
      nullableString(profile['username']) ??
      '用户';

  factory AuthSession.fromMap(Map<String, dynamic> map,
      {String? fallbackRole}) {
    final data = mapValue(map['data']).isNotEmpty ? mapValue(map['data']) : map;
    final token =
        stringValue(firstValue(data, <String>['token', 'access_token']));
    final role = stringValue(
        firstValue(data, <String>['role', 'user_type']) ?? fallbackRole ?? '');
    final expiry = parseDateTime(
            firstValue(data, <String>['expires_at', 'expiresAt', 'expiry'])) ??
        DateTime.now().add(const Duration(hours: 12));
    final profile = _sanitiseProfile(data);
    return AuthSession(
      token: token,
      role: role,
      userId: intValue(firstValue(data, <String>['id', 'user_id'])),
      expiresAt: expiry,
      profile: profile,
    );
  }

  factory AuthSession.fromStorage(Map<String, dynamic> map) {
    return AuthSession(
      token: stringValue(map['token']),
      role: stringValue(map['role']),
      userId: intValue(map['userId'] ?? map['user_id']),
      expiresAt: parseDateTime(map['expires_at'] ?? map['expiresAt']) ??
          DateTime.now(),
      profile: _sanitiseProfile(mapValue(map['profile'])),
    );
  }

  Map<String, dynamic> toJson() => <String, dynamic>{
        'token': token,
        'role': role,
        'userId': userId,
        'expires_at': expiresAt.toUtc().toIso8601String(),
        'profile': _sanitiseProfile(profile),
      };

  static Map<String, dynamic> _sanitiseProfile(Map<String, dynamic> source) {
    final result = Map<String, dynamic>.from(source);
    result.removeWhere((key, _) => _credentialKeys.contains(key));
    return result;
  }
}
