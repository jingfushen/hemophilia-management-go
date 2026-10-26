import 'dart:convert';

import '../../core/api_client.dart';
import '../../models/models.dart';

/// The transport boundary for the doctor workspace.
///
/// Endpoints in the legacy installation do not all use the same pagination
/// names or response envelope.  This service normalises those differences so
/// the widgets only need to render typed data.
class DoctorApi {
  const DoctorApi(this.client);

  final ApiClient client;

  Future<DoctorStats> loadStats() async {
    final responses = await Future.wait<ApiEnvelope>(<Future<ApiEnvelope>>[
      client.get('/医生管理系统/api/patients.php',
          query: <String, String>{'action': 'stats'}),
      client.get('/医生管理系统/api/records.php',
          query: <String, String>{'action': 'stats'}),
    ]);
    final patients = responses[0].dataMap;
    final records = responses[1].dataMap;
    return DoctorStats(
      totalPatients:
          _int(patients, <String>['totalPatients', 'total_patients', 'count']),
      lowActivityPatients: _int(
        patients,
        <String>[
          'lowActivityPatients',
          'low_activity_patients',
          'lowActivity',
          'low_activity'
        ],
      ),
      totalRecords:
          _int(records, <String>['totalRecords', 'total_records', 'count']),
      todayRecords:
          _int(records, <String>['todayRecords', 'today_records', 'today']),
    );
  }

  Future<DoctorPage<Patient>> listPatients({
    int page = 1,
    int pageSize = 20,
    String search = '',
    String type = '',
    String province = '',
  }) async {
    final query = <String, String>{
      'action': 'list',
      'page': '$page',
      'pageSize': '$pageSize',
    };
    _put(query, 'search', search);
    _put(query, 'type', type);
    _put(query, 'province', province);
    final response = await client.get('/医生管理系统/api/patients.php', query: query);
    final payload = response.dataMap;
    final values =
        _list(payload['list'] ?? payload['patients'] ?? response.data);
    return DoctorPage<Patient>(
      items: values.map(Patient.fromJson).toList(growable: false),
      page: _int(payload, <String>['page', 'currentPage', 'current_page'],
          fallback: page),
      pageSize: _int(payload, <String>['pageSize', 'page_size', 'limit'],
          fallback: pageSize),
      total: _int(payload, <String>['total', 'totalCount', 'total_count'],
          fallback: values.length),
    );
  }

  Future<Patient> patientDetail(int id) async {
    final response = await client.get(
      '/医生管理系统/api/patients.php',
      query: <String, String>{'action': 'detail', 'id': '$id'},
    );
    final payload = response.dataMap;
    final value =
        _map(payload['patient'] ?? payload['detail'] ?? response.data);
    return Patient.fromJson(value);
  }

  Future<List<InjectionRecord>> patientRecords(int patientId) async {
    final response = await client.get(
      '/医生管理系统/api/records.php',
      query: <String, String>{'action': 'patient', 'patientId': '$patientId'},
    );
    final payload = response.dataMap;
    final values =
        _list(payload['list'] ?? payload['records'] ?? response.data);
    return values.map(InjectionRecord.fromJson).toList(growable: false);
  }

  Future<DoctorPage<InjectionRecord>> listRecords({
    int page = 1,
    int pageSize = 20,
    String patientName = '',
    String factorType = '',
    String dateFrom = '',
    String dateTo = '',
  }) async {
    final query = <String, String>{
      'action': 'list',
      'page': '$page',
      'pageSize': '$pageSize',
    };
    _put(query, 'patientName', patientName);
    _put(query, 'factorType', factorType);
    _put(query, 'dateFrom', dateFrom);
    _put(query, 'dateTo', dateTo);
    final response = await client.get('/医生管理系统/api/records.php', query: query);
    final payload = response.dataMap;
    final values =
        _list(payload['list'] ?? payload['records'] ?? response.data);
    return DoctorPage<InjectionRecord>(
      items: values.map(InjectionRecord.fromJson).toList(growable: false),
      page: _int(payload, <String>['page', 'currentPage', 'current_page'],
          fallback: page),
      pageSize: _int(payload, <String>['pageSize', 'page_size', 'limit'],
          fallback: pageSize),
      total: _int(payload, <String>['total', 'totalCount', 'total_count'],
          fallback: values.length),
    );
  }

  Future<DoctorMessages> listMessages({
    int page = 1,
    int pageSize = 20,
    String department = 'all',
    String antibody = 'all',
    String status = 'all',
  }) async {
    // The original PHP endpoint calls this parameter `limit`; pageSize is
    // accepted by newer deployments.  Sending only the canonical legacy name
    // avoids ambiguity while the result parser accepts both response forms.
    final response = await client.get(
      '/医生查看留言/api/get_messages.php',
      query: <String, String>{
        'department': department,
        'antibody': antibody,
        'status': status,
        'page': '$page',
        'limit': '$pageSize',
      },
    );
    final payload = response.dataMap;
    final pagination = _map(payload['pagination']);
    final statistics = _map(payload['statistics']);
    final rawMessages = _list(payload['messages']);
    return DoctorMessages(
      items: rawMessages.map(_messageFromJson).toList(growable: false),
      page: _int(pagination, <String>['page', 'currentPage', 'current_page'],
          fallback: page),
      pageSize: _int(pagination, <String>['limit', 'pageSize', 'page_size'],
          fallback: pageSize),
      total: _int(pagination, <String>['total', 'totalCount', 'total_count'],
          fallback: rawMessages.length),
      totalPages: _int(
        pagination,
        <String>['total_pages', 'totalPages', 'pages'],
        fallback: _pages(
            _int(pagination, <String>['total'], fallback: rawMessages.length),
            pageSize),
      ),
      statistics: MessageStatistics(
        total: _int(statistics, <String>['total', 'count']),
        pending: _int(statistics, <String>['pending']),
        replied: _int(statistics, <String>['replied']),
        todayNew: _int(statistics, <String>['today_new', 'todayNew', 'today']),
      ),
    );
  }

  Future<void> replyMessage(
      {required int messageId,
      required int doctorId,
      required String content}) async {
    await client.post(
      '/医生查看留言/api/reply_message.php',
      body: <String, dynamic>{
        'message_id': messageId,
        // This value is always supplied by the authenticated session in the
        // page; it is never read from a URL or a user-editable field.
        'doctor_id': doctorId,
        'reply_content': content.trim(),
      },
    );
  }

  Future<Doctor> doctorInfo(int doctorId) async {
    final response = await client.get(
      '/api/get_doctor_info.php',
      query: <String, String>{'doctor_id': '$doctorId'},
    );
    final payload = response.dataMap;
    return Doctor.fromJson(
        _map(payload['doctor'] ?? payload['info'] ?? response.data));
  }
}

class DoctorPage<T> {
  const DoctorPage(
      {required this.items,
      required this.page,
      required this.pageSize,
      required this.total});

  final List<T> items;
  final int page;
  final int pageSize;
  final int total;

  int get totalPages => total <= 0 ? 0 : (total + pageSize - 1) ~/ pageSize;
}

class DoctorStats {
  const DoctorStats(
      {this.totalPatients = 0,
      this.lowActivityPatients = 0,
      this.totalRecords = 0,
      this.todayRecords = 0});

  final int totalPatients;
  final int lowActivityPatients;
  final int totalRecords;
  final int todayRecords;
}

class DoctorMessages {
  const DoctorMessages({
    required this.items,
    required this.page,
    required this.pageSize,
    required this.total,
    required this.totalPages,
    required this.statistics,
  });

  final List<MedicalMessage> items;
  final int page;
  final int pageSize;
  final int total;
  final int totalPages;
  final MessageStatistics statistics;
}

class MessageStatistics {
  const MessageStatistics(
      {this.total = 0, this.pending = 0, this.replied = 0, this.todayNew = 0});

  final int total;
  final int pending;
  final int replied;
  final int todayNew;
}

String doctorErrorMessage(Object error) {
  if (error is ApiException) {
    if (error.statusCode == 403) return '当前医生账号已停用，暂时无法访问医生工作台';
    if (error.statusCode == 401) return '登录已过期，请重新登录';
    return error.message.isEmpty ? '请求失败，请稍后重试' : error.message;
  }
  return '网络异常，请检查连接后重试';
}

void _put(Map<String, String> query, String key, String value) {
  final trimmed = value.trim();
  if (trimmed.isNotEmpty) query[key] = trimmed;
}

int _pages(int total, int pageSize) =>
    total <= 0 || pageSize <= 0 ? 0 : (total + pageSize - 1) ~/ pageSize;

int _int(Map<String, dynamic> map, List<String> keys, {int fallback = 0}) {
  for (final key in keys) {
    final value = map[key];
    if (value is int) return value;
    if (value is num) return value.toInt();
    final parsed = int.tryParse('$value');
    if (parsed != null) return parsed;
  }
  return fallback;
}

Map<String, dynamic> _map(dynamic value) {
  if (value is Map) return Map<String, dynamic>.from(value);
  return <String, dynamic>{};
}

List<Map<String, dynamic>> _list(dynamic value) {
  if (value is List)
    return value.whereType<Map>().map(_map).toList(growable: false);
  if (value is Map) return <Map<String, dynamic>>[_map(value)];
  return <Map<String, dynamic>>[];
}

MedicalMessage _messageFromJson(Map<String, dynamic> json) {
  final copy = Map<String, dynamic>.from(json);
  final images = copy['images'] ?? copy['image_urls'] ?? copy['imageUrls'];
  if (images is String && images.trim().isNotEmpty) {
    try {
      final decoded = jsonDecode(images);
      if (decoded is List) copy['images'] = decoded;
    } on FormatException {
      // Keep malformed legacy image JSON out of the UI.
      copy['images'] = <String>[];
    }
  }
  final reply = _map(copy['reply']);
  if (reply.isEmpty && copy['reply_content'] != null) {
    copy['reply'] = <String, dynamic>{
      'id': copy['reply_id'] ?? 0,
      'content': copy['reply_content'],
      'doctor_name': copy['doctor_name'],
      'doctor_hospital': copy['doctor_hospital'],
      'created_at': copy['reply_created_at'],
    };
  }
  return MedicalMessage.fromJson(copy);
}
