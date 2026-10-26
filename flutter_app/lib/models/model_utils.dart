DateTime? parseDateTime(dynamic value) {
  if (value == null) return null;
  if (value is DateTime) return value.toLocal();
  if (value is num) {
    final number = value.toInt();
    final millis = number.abs() < 100000000000 ? number * 1000 : number;
    return DateTime.fromMillisecondsSinceEpoch(millis, isUtc: true).toLocal();
  }
  final text = '$value'.trim();
  if (text.isEmpty) return null;
  final parsed = DateTime.tryParse(text);
  if (parsed != null) return parsed.toLocal();
  final number = int.tryParse(text);
  if (number == null) return null;
  final millis = number.abs() < 100000000000 ? number * 1000 : number;
  return DateTime.fromMillisecondsSinceEpoch(millis, isUtc: true).toLocal();
}

String stringValue(dynamic value, [String fallback = '']) {
  if (value == null) return fallback;
  if (value is String) return value;
  return '$value';
}

int intValue(dynamic value, [int fallback = 0]) {
  if (value is int) return value;
  if (value is num) return value.toInt();
  return int.tryParse(stringValue(value).trim()) ?? fallback;
}

double doubleValue(dynamic value, [double fallback = 0]) {
  if (value is num) return value.toDouble();
  return double.tryParse(stringValue(value).trim()) ?? fallback;
}

bool boolValue(dynamic value, [bool fallback = false]) {
  if (value is bool) return value;
  if (value is num) return value != 0;
  switch (stringValue(value).trim().toLowerCase()) {
    case '1':
    case 'true':
    case 'yes':
    case 'y':
    case '是':
      return true;
    case '0':
    case 'false':
    case 'no':
    case 'n':
    case '否':
      return false;
    default:
      return fallback;
  }
}

Map<String, dynamic> mapValue(dynamic value) {
  if (value is Map) return Map<String, dynamic>.from(value);
  return <String, dynamic>{};
}

List<Map<String, dynamic>> mapListValue(dynamic value) {
  if (value is! List) return <Map<String, dynamic>>[];
  return value.whereType<Map>().map(mapValue).toList(growable: false);
}

dynamic firstValue(Map<String, dynamic> map, List<String> keys) {
  for (final key in keys) {
    if (map.containsKey(key) && map[key] != null) return map[key];
  }
  return null;
}

String? nullableString(dynamic value) {
  final result = stringValue(value).trim();
  return result.isEmpty ? null : result;
}
