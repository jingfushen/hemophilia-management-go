import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

import 'package:hemophilia_care/core/api_client.dart';
import 'package:hemophilia_care/core/auth_api.dart';
import 'package:hemophilia_care/models/auth_session.dart';

void main() {
  test('uses the patient, doctor and administrator login paths', () async {
    final requests = <http.BaseRequest>[];
    final client = ApiClient(
      baseUrl: 'https://api.example.test',
      httpClient: MockClient((request) async {
        requests.add(request);
        if (request.url.path == '/api/patient_login.php') {
          return http.Response(
            '{"success":true,"data":{"token":"patient-token","id":"11"}}',
            200,
          );
        }
        if (request.url.path == '/api/doctor_login.php') {
          return http.Response(
            '{"success":true,"data":{"access_token":"doctor-token","user_id":22}}',
            200,
          );
        }
        if (request.url.path == '/%E7%AE%A1%E7%90%86%E5%91%98/api/admin.php') {
          return http.Response(
            '{"success":true,"data":{"token":"admin-token","id":33,"role":"super_admin","username":"root"}}',
            200,
          );
        }
        return http.Response('{"message":"unexpected path"}', 404);
      }),
    );
    final api = AuthApi(client);

    final patient = await api.loginPatient(' 13800138000 ', 'patient-password');
    final doctor = await api.loginDoctor(' 13900139000 ', 'doctor-password');
    final admin = await api.loginAdmin(' root ', 'admin-password');

    expect(patient.token, 'patient-token');
    expect(patient.role, 'patient');
    expect(patient.userId, 11);
    expect(doctor.token, 'doctor-token');
    expect(doctor.role, 'doctor');
    expect(doctor.userId, 22);
    expect(admin.token, 'admin-token');
    expect(admin.userId, 33);
    client.close();

    expect(requests, hasLength(3));
    expect(requests[0].method, 'POST');
    expect(requests[0].url.path, '/api/patient_login.php');
    expect(
      jsonDecode((requests[0] as http.Request).body),
      <String, dynamic>{
        'phone': '13800138000',
        'password': 'patient-password',
      },
    );
    expect(requests[1].method, 'POST');
    expect(requests[1].url.path, '/api/doctor_login.php');
    expect(
      jsonDecode((requests[1] as http.Request).body),
      <String, dynamic>{
        'phone': '13900139000',
        'password': 'doctor-password',
      },
    );
    expect(requests[2].method, 'POST');
    expect(requests[2].url.path, '/%E7%AE%A1%E7%90%86%E5%91%98/api/admin.php');
    expect(
        requests[2].url.queryParameters, <String, String>{'action': 'login'});
    expect(
      jsonDecode((requests[2] as http.Request).body),
      <String, dynamic>{
        'username': 'root',
        'password': 'admin-password',
      },
    );
  });

  test('normalizes super_admin permission while preserving profile role',
      () async {
    final client = ApiClient(
      baseUrl: 'https://api.example.test',
      httpClient: MockClient((request) async => http.Response(
            '{"success":true,"data":{"token":"t","id":1,"role":"super_admin","name":"系统管理员"}}',
            200,
            headers: <String, String>{
              'content-type': 'application/json; charset=utf-8',
            },
          )),
    );

    final session = await AuthApi(client).loginAdmin('admin', 'secret');

    expect(session.role, 'admin');
    expect(session.profile['role'], 'super_admin');
    expect(session.profile['name'], '系统管理员');
    expect(session.displayName, '系统管理员');
    client.close();
  });

  test('sanitizes credential fields from a login profile', () {
    final session = AuthSession.fromMap(
      <String, dynamic>{
        'data': <String, dynamic>{
          'token': 'login-token',
          'access_token': 'access-token',
          'authToken': 'auth-token',
          'expires_at': '2030-01-02T03:04:05Z',
          'expiresAt': '2031-01-02T03:04:05Z',
          'expiry': '2032-01-02T03:04:05Z',
          'sessionExpire': '2033-01-02T03:04:05Z',
          'id': '7',
          'role': 'super_admin',
          'name': '管理员',
        },
      },
      fallbackRole: 'admin',
    );

    expect(session.token, 'login-token');
    expect(session.userId, 7);
    expect(session.expiresAt.toUtc(), DateTime.utc(2030, 1, 2, 3, 4, 5));
    expect(session.profile['role'], 'super_admin');
    expect(session.profile['name'], '管理员');
    _expectProfileContainsNoCredentials(session.profile);
  });

  test('sanitizes credential fields from storage while retaining super_admin',
      () {
    final session = AuthSession.fromStorage(<String, dynamic>{
      'token': 'stored-token',
      'role': 'admin',
      'userId': '8',
      'expires_at': '2030-02-03T04:05:06Z',
      'profile': <String, dynamic>{
        'role': 'super_admin',
        'name': 'Stored admin',
        'token': 'profile-token',
        'access_token': 'profile-access-token',
        'authToken': 'profile-auth-token',
        'expires_at': 'profile-expiry',
        'expiresAt': 'profile-expiry-2',
        'expiry': 'profile-expiry-3',
        'sessionExpire': 'profile-expiry-4',
      },
    });

    expect(session.token, 'stored-token');
    expect(session.userId, 8);
    expect(session.expiresAt.toUtc(), DateTime.utc(2030, 2, 3, 4, 5, 6));
    expect(session.profile['role'], 'super_admin');
    expect(session.profile['name'], 'Stored admin');
    _expectProfileContainsNoCredentials(session.profile);
  });

  test('toJson keeps credentials only at top level and sanitizes profile', () {
    final session = AuthSession.fromMap(<String, dynamic>{
      'token': 'json-token',
      'role': 'admin',
      'id': 9,
      'expires_at': '2030-03-04T05:06:07Z',
      'role_description': 'system administrator',
      'profile': <String, dynamic>{
        'role': 'super_admin',
        'token': 'should-not-be-nested',
        'access_token': 'should-not-be-nested',
        'authToken': 'should-not-be-nested',
        'expires_at': 'should-not-be-nested',
        'expiresAt': 'should-not-be-nested',
        'expiry': 'should-not-be-nested',
        'sessionExpire': 'should-not-be-nested',
      },
    });

    final json = session.toJson();
    expect(json['token'], 'json-token');
    expect(json['expires_at'], '2030-03-04T05:06:07.000Z');
    expect(json['role'], 'admin');
    expect(json['userId'], 9);
    final profile = json['profile'] as Map<String, dynamic>;
    expect(profile['role'], 'admin');
    expect(profile['role_description'], 'system administrator');
    _expectProfileContainsNoCredentials(profile);
  });
}

void _expectProfileContainsNoCredentials(Map<String, dynamic> profile) {
  for (final key in <String>[
    'token',
    'access_token',
    'authToken',
    'expires_at',
    'expiresAt',
    'expiry',
    'sessionExpire',
  ]) {
    expect(profile, isNot(contains(key)), reason: 'profile leaked $key');
  }
}
