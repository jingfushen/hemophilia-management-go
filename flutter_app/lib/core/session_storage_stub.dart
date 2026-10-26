import 'dart:convert';

/// In-memory fallback for non-web targets and unit tests.
class SessionStorage {
  static String? _value;

  Future<Map<String, dynamic>?> read() async {
    final raw = _value;
    if (raw == null || raw.isEmpty) return null;
    try {
      final decoded = jsonDecode(raw);
      return decoded is Map ? Map<String, dynamic>.from(decoded) : null;
    } on FormatException {
      return null;
    }
  }

  Future<void> write(Map<String, dynamic> value) async {
    _value = jsonEncode(value);
  }

  Future<void> clear() async {
    _value = null;
  }
}
