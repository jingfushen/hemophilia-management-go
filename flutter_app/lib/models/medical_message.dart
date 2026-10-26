import 'model_utils.dart';

class MedicalReply {
  const MedicalReply({
    required this.id,
    this.content = '',
    this.doctorName = '',
    this.doctorHospital = '',
    this.createdAt,
  });

  final int id;
  final String content;
  final String doctorName;
  final String doctorHospital;
  final DateTime? createdAt;

  factory MedicalReply.fromJson(Map<String, dynamic> json) => MedicalReply(
        id: intValue(json['id']),
        content: stringValue(json['content']),
        doctorName: stringValue(json['doctor_name'] ?? json['doctorName']),
        doctorHospital:
            stringValue(json['doctor_hospital'] ?? json['doctorHospital']),
        createdAt: parseDateTime(json['created_at'] ?? json['createdAt']),
      );
}

class MedicalMessage {
  const MedicalMessage({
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
    this.reply,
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
  final MedicalReply? reply;

  factory MedicalMessage.fromJson(Map<String, dynamic> json) => MedicalMessage(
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
        images: (json['images'] is List)
            ? (json['images'] as List)
                .map(stringValue)
                .where((value) => value.isNotEmpty)
                .toList()
            : <String>[],
        dicomBatchId:
            nullableString(json['dicom_batch_id'] ?? json['dicomBatchId']),
        status: stringValue(json['status']),
        createdAt: parseDateTime(json['created_at'] ?? json['createdAt']),
        updatedAt: parseDateTime(json['updated_at'] ?? json['updatedAt']),
        reply: mapValue(json['reply']).isEmpty
            ? null
            : MedicalReply.fromJson(mapValue(json['reply'])),
      );
}
