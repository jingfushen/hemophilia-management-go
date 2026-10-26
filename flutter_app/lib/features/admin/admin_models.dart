import 'dart:convert';

import '../../models/model_utils.dart';

/// The admin API deliberately returns plain maps. These small value objects
/// keep the UI typed while retaining the fields needed by the legacy PHP
/// endpoint.
class AdminStats {
  const AdminStats(
      {this.totalPatients = 0,
      this.totalDoctors = 0,
      this.pendingMessages = 0,
      this.todayLogins = 0});

  final int totalPatients;
  final int totalDoctors;
  final int pendingMessages;
  final int todayLogins;

  factory AdminStats.fromJson(Map<String, dynamic> json) => AdminStats(
        totalPatients:
            intValue(json['totalPatients'] ?? json['total_patients']),
        totalDoctors: intValue(json['totalDoctors'] ?? json['total_doctors']),
        pendingMessages:
            intValue(json['pendingMessages'] ?? json['pending_messages']),
        todayLogins: intValue(json['todayLogins'] ?? json['today_logins']),
      );
}

class AdminActivity {
  const AdminActivity(
      {this.time, this.user = '', this.action = '', this.status = ''});

  final DateTime? time;
  final String user;
  final String action;
  final String status;

  factory AdminActivity.fromJson(Map<String, dynamic> json) => AdminActivity(
        time: parseDateTime(json['time'] ?? json['login_time']),
        user: stringValue(json['user'] ?? json['user_name']),
        action: stringValue(json['action']),
        status: stringValue(json['status']),
      );
}

class AdminPatient {
  const AdminPatient({
    required this.id,
    this.phone = '',
    this.name = '',
    this.gender = 'male',
    this.age,
    this.hemophiliaType = 'A',
    this.province = '',
    this.city = '',
    this.weight,
    this.baselineActivity,
    this.halfLife,
    this.recoveryRate,
    this.inhibitor = false,
    this.registrationDate,
  });

  final int id;
  final String phone;
  final String name;
  final String gender;
  final int? age;
  final String hemophiliaType;
  final String province;
  final String city;
  final double? weight;
  final double? baselineActivity;
  final double? halfLife;
  final double? recoveryRate;
  final bool inhibitor;
  final DateTime? registrationDate;

  factory AdminPatient.fromJson(Map<String, dynamic> json) => AdminPatient(
        id: intValue(json['id']),
        phone: stringValue(json['phone']),
        name: stringValue(json['name']),
        gender: stringValue(json['gender'], 'male'),
        age: json['age'] == null ? null : intValue(json['age']),
        hemophiliaType:
            stringValue(json['hemophilia_type'] ?? json['hemophiliaType'], 'A'),
        province: stringValue(json['province']),
        city: stringValue(json['city']),
        weight: _nullableDouble(json['weight']),
        baselineActivity: _nullableDouble(
            json['baseline_activity'] ?? json['baselineActivity']),
        halfLife: _nullableDouble(json['half_life'] ?? json['halfLife']),
        recoveryRate:
            _nullableDouble(json['recovery_rate'] ?? json['recoveryRate']),
        inhibitor: boolValue(json['inhibitor']),
        registrationDate: parseDateTime(
            json['registration_date'] ?? json['registrationDate']),
      );

  static double? _nullableDouble(dynamic value) =>
      value == null || stringValue(value).trim().isEmpty
          ? null
          : doubleValue(value);

  Map<String, dynamic> toPayload({String? password}) => <String, dynamic>{
        'phone': phone.trim(),
        'name': name.trim(),
        'gender': gender,
        'age': age,
        'hemophilia_type': hemophiliaType,
        'province': province.trim(),
        'city': city.trim(),
        'weight': weight,
        'baseline_activity': baselineActivity,
        'half_life': halfLife,
        'recovery_rate': recoveryRate,
        'inhibitor': inhibitor ? 1 : 0,
        if (password != null && password.isNotEmpty) 'password': password,
      };
}

class AdminDoctor {
  const AdminDoctor({
    required this.id,
    this.phone = '',
    this.name = '',
    this.hospital = '',
    this.department = '',
    this.status = true,
    this.createdAt,
  });

  final int id;
  final String phone;
  final String name;
  final String hospital;
  final String department;
  final bool status;
  final DateTime? createdAt;

  factory AdminDoctor.fromJson(Map<String, dynamic> json) => AdminDoctor(
        id: intValue(json['id']),
        phone: stringValue(json['phone']),
        name: stringValue(json['name']),
        hospital: stringValue(json['hospital']),
        department: stringValue(json['department']),
        status: json.containsKey('status') ? boolValue(json['status']) : true,
        createdAt: parseDateTime(json['created_at'] ?? json['createdAt']),
      );

  Map<String, dynamic> toPayload({String? password}) => <String, dynamic>{
        'phone': phone.trim(),
        'name': name.trim(),
        'hospital': hospital.trim(),
        'department': department.trim(),
        'status': status ? 1 : 0,
        if (password != null && password.isNotEmpty) 'password': password,
      };
}

class AdminMessage {
  const AdminMessage({
    required this.id,
    this.patientId,
    this.patientName = '',
    this.phone = '',
    this.age,
    this.province = '',
    this.city = '',
    this.antibody = '',
    this.department = '',
    this.medicalInsuranceType = '',
    this.content = '',
    this.images = const <String>[],
    this.dicomBatchId,
    this.status = '',
    this.createdAt,
    this.updatedAt,
    this.doctorName = '',
    this.replyContent = '',
    this.replyTime,
  });

  final int id;
  final int? patientId;
  final String patientName;
  final String phone;
  final int? age;
  final String province;
  final String city;
  final String antibody;
  final String department;
  final String medicalInsuranceType;
  final String content;
  final List<String> images;
  final String? dicomBatchId;
  final String status;
  final DateTime? createdAt;
  final DateTime? updatedAt;
  final String doctorName;
  final String replyContent;
  final DateTime? replyTime;

  factory AdminMessage.fromJson(Map<String, dynamic> json) => AdminMessage(
        id: intValue(json['id']),
        patientId:
            json['patient_id'] == null ? null : intValue(json['patient_id']),
        patientName: stringValue(json['patient_name'] ?? json['patientName']),
        phone: stringValue(json['phone']),
        age: json['age'] == null ? null : intValue(json['age']),
        province: stringValue(json['province']),
        city: stringValue(json['city']),
        antibody: stringValue(json['antibody']),
        department: stringValue(json['department']),
        medicalInsuranceType: stringValue(
            json['medical_insurance_type'] ?? json['medicalInsuranceType']),
        content: stringValue(json['content']),
        images: parseImages(json['images']),
        dicomBatchId:
            nullableString(json['dicom_batch_id'] ?? json['dicomBatchId']),
        status: stringValue(json['status']),
        createdAt: parseDateTime(json['created_at'] ?? json['createdAt']),
        updatedAt: parseDateTime(json['updated_at'] ?? json['updatedAt']),
        doctorName: stringValue(json['doctor_name'] ?? json['doctorName']),
        replyContent:
            stringValue(json['reply_content'] ?? json['replyContent']),
        replyTime: parseDateTime(json['reply_time'] ?? json['replyTime']),
      );

  static List<String> parseImages(dynamic value) {
    if (value is String) {
      final raw = value.trim();
      if (raw.isEmpty) return const <String>[];
      try {
        final decoded = jsonDecode(raw);
        if (decoded is List)
          return decoded
              .map(stringValue)
              .where((item) => item.trim().isNotEmpty)
              .toList(growable: false);
      } on Object {
        // Some historical rows contain one plain URL rather than JSON.
      }
      return <String>[raw];
    }
    if (value is List)
      return value
          .map(stringValue)
          .where((item) => item.trim().isNotEmpty)
          .toList(growable: false);
    return const <String>[];
  }
}

class AdminLog {
  const AdminLog({
    this.id = 0,
    this.userType = '',
    this.userId = 0,
    this.userName = '',
    this.loginTime,
    this.ipAddress = '',
    this.userAgent = '',
    this.status = '',
  });

  final int id;
  final String userType;
  final int userId;
  final String userName;
  final DateTime? loginTime;
  final String ipAddress;
  final String userAgent;
  final String status;

  factory AdminLog.fromJson(Map<String, dynamic> json) => AdminLog(
        id: intValue(json['id']),
        userType: stringValue(json['user_type'] ?? json['userType']),
        userId: intValue(json['user_id'] ?? json['userId']),
        userName: stringValue(json['user_name'] ?? json['userName']),
        loginTime: parseDateTime(json['login_time'] ?? json['loginTime']),
        ipAddress: stringValue(json['ip_address'] ?? json['ipAddress']),
        userAgent: stringValue(json['user_agent'] ?? json['userAgent']),
        status: stringValue(json['status']),
      );
}
