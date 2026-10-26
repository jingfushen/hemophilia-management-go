import '../../core/api_client.dart';
import 'admin_models.dart';

/// API adapter for the administrator workspace. It intentionally does not
/// create its own client: the shell passes the client owned by AppController,
/// which is where the current bearer token is attached.
class AdminApi {
  const AdminApi(this.client);

  final ApiClient client;

  static const _adminPath = '/管理员/api/admin.php';
  static const _patientsPath = '/管理员/api/patients.php';
  static const _doctorsPath = '/管理员/api/doctors.php';
  static const _messagesPath = '/管理员/api/messages.php';
  static const _logsPath = '/管理员/api/logs.php';

  Future<AdminStats> stats() async {
    final response = await client
        .get(_adminPath, query: <String, String>{'action': 'stats'});
    return AdminStats.fromJson(_asMap(response.data));
  }

  Future<List<AdminActivity>> recentActivity() async {
    final response = await client
        .get(_adminPath, query: <String, String>{'action': 'recent-activity'});
    return _asList(response.data)
        .map(AdminActivity.fromJson)
        .toList(growable: false);
  }

  Future<List<AdminPatient>> patients(
      {String search = '', String type = '', String province = ''}) async {
    final query = <String, String>{'action': 'list'};
    _put(query, 'search', search);
    _put(query, 'type', type);
    _put(query, 'province', province);
    final response = await client.get(_patientsPath, query: query);
    return _asList(response.data)
        .map(AdminPatient.fromJson)
        .toList(growable: false);
  }

  Future<AdminPatient> patientDetail(int id) async {
    final response = await client.get(_patientsPath,
        query: <String, String>{'action': 'detail', 'id': '$id'});
    return AdminPatient.fromJson(_asMap(response.data));
  }

  Future<void> createPatient(AdminPatient patient, String password) async {
    await client.post(_patientsPath,
        query: <String, String>{'action': 'create'},
        body: patient.toPayload(password: password));
  }

  Future<void> updatePatient(AdminPatient patient, {String? password}) async {
    await client.post(
      _patientsPath,
      query: <String, String>{'action': 'update', 'id': '${patient.id}'},
      body: patient.toPayload(password: password),
    );
  }

  Future<void> deletePatient(int id) async {
    await client.delete(_patientsPath, query: <String, String>{'id': '$id'});
  }

  Future<List<AdminDoctor>> doctors(
      {String search = '', String hospital = ''}) async {
    final query = <String, String>{'action': 'list'};
    _put(query, 'search', search);
    _put(query, 'hospital', hospital);
    final response = await client.get(_doctorsPath, query: query);
    return _asList(response.data)
        .map(AdminDoctor.fromJson)
        .toList(growable: false);
  }

  Future<AdminDoctor> doctorDetail(int id) async {
    final response = await client.get(_doctorsPath,
        query: <String, String>{'action': 'detail', 'id': '$id'});
    return AdminDoctor.fromJson(_asMap(response.data));
  }

  Future<void> createDoctor(AdminDoctor doctor, String password) async {
    await client.post(_doctorsPath,
        query: <String, String>{'action': 'create'},
        body: doctor.toPayload(password: password));
  }

  Future<void> updateDoctor(AdminDoctor doctor, {String? password}) async {
    await client.post(
      _doctorsPath,
      query: <String, String>{'action': 'update', 'id': '${doctor.id}'},
      body: doctor.toPayload(password: password),
    );
  }

  Future<void> deleteDoctor(int id) async {
    await client.delete(_doctorsPath, query: <String, String>{'id': '$id'});
  }

  Future<List<AdminMessage>> messages(
      {String department = '', String status = ''}) async {
    final query = <String, String>{'action': 'list'};
    _put(query, 'department', department);
    _put(query, 'status', status);
    final response = await client.get(_messagesPath, query: query);
    return _asList(response.data)
        .map(AdminMessage.fromJson)
        .toList(growable: false);
  }

  Future<AdminMessage> messageDetail(int id) async {
    final response = await client.get(_messagesPath,
        query: <String, String>{'action': 'detail', 'id': '$id'});
    return AdminMessage.fromJson(_asMap(response.data));
  }

  Future<void> deleteMessage(int id) async {
    await client.delete(_messagesPath, query: <String, String>{'id': '$id'});
  }

  Future<List<AdminLog>> logs(
      {String userType = '', String dateFrom = '', String dateTo = ''}) async {
    final query = <String, String>{'action': 'list'};
    _put(query, 'userType', userType);
    _put(query, 'dateFrom', dateFrom);
    _put(query, 'dateTo', dateTo);
    final response = await client.get(_logsPath, query: query);
    return _asList(response.data)
        .map(AdminLog.fromJson)
        .take(100)
        .toList(growable: false);
  }

  static void _put(Map<String, String> query, String key, String value) {
    final normalized = value.trim();
    if (normalized.isNotEmpty) query[key] = normalized;
  }

  static Map<String, dynamic> _asMap(dynamic value) {
    if (value is Map) return Map<String, dynamic>.from(value);
    return <String, dynamic>{};
  }

  static List<Map<String, dynamic>> _asList(dynamic value) {
    if (value is List) {
      return value
          .whereType<Map>()
          .map((item) => Map<String, dynamic>.from(item))
          .toList(growable: false);
    }
    // Keep this tolerant of a paginated shape from a newer backend, without
    // inventing pagination in the UI. Admin endpoints remain arrays today.
    if (value is Map) {
      final map = Map<String, dynamic>.from(value);
      for (final key in const <String>['list', 'items', 'data']) {
        final candidate = map[key];
        if (candidate is List) return _asList(candidate);
      }
    }
    return const <Map<String, dynamic>>[];
  }
}
