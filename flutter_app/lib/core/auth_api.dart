import '../models/auth_session.dart';
import 'api_client.dart';

class AuthApi {
  const AuthApi(this.client);

  final ApiClient client;

  Future<AuthSession> loginPatient(String phone, String password) async {
    final response = await client.post(
      '/api/patient_login.php',
      body: <String, dynamic>{'phone': phone.trim(), 'password': password},
    );
    return AuthSession.fromMap(
      <String, dynamic>{'data': response.data},
      fallbackRole: 'patient',
    );
  }

  Future<AuthSession> loginDoctor(String phone, String password) async {
    final response = await client.post(
      '/api/doctor_login.php',
      body: <String, dynamic>{'phone': phone.trim(), 'password': password},
    );
    return AuthSession.fromMap(
      <String, dynamic>{'data': response.data},
      fallbackRole: 'doctor',
    );
  }

  Future<AuthSession> loginAdmin(String username, String password) async {
    final response = await client.post(
      '/管理员/api/admin.php?action=login',
      body: <String, dynamic>{
        'username': username.trim(),
        'password': password
      },
    );
    final session = AuthSession.fromMap(
      <String, dynamic>{'data': response.data},
      fallbackRole: 'admin',
    );
    // Keep the database's legacy role in profile, but use the stable route
    // permission understood by the Flutter client.
    return AuthSession(
      token: session.token,
      role: 'admin',
      userId: session.userId,
      expiresAt: session.expiresAt,
      profile: session.profile,
    );
  }

  Future<void> registerPatient(Map<String, dynamic> values) async {
    await client.post('/api/patient_register.php', body: values);
  }
}
