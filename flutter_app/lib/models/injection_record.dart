import 'model_utils.dart';

class InjectionRecord {
  const InjectionRecord({
    required this.id,
    required this.patientId,
    this.patientName,
    this.injectionTime,
    this.injectionDosage,
    this.factorType,
    this.postInjectionActivity,
    this.injectionSite,
    this.bleedingSite,
    this.bleedingSide,
    this.notes,
    this.recordedBy,
    this.createdAt,
  });

  final int id;
  final int patientId;
  final String? patientName;
  final DateTime? injectionTime;
  final double? injectionDosage;
  final String? factorType;
  final double? postInjectionActivity;
  final String? injectionSite;
  final String? bleedingSite;
  final String? bleedingSide;
  final String? notes;
  final String? recordedBy;
  final DateTime? createdAt;

  factory InjectionRecord.fromJson(Map<String, dynamic> json) =>
      InjectionRecord(
        id: intValue(json['id']),
        patientId: intValue(json['patient_id'] ?? json['patientId']),
        patientName:
            nullableString(json['patient_name'] ?? json['patientName']),
        injectionTime:
            parseDateTime(json['injection_time'] ?? json['injectionTime']),
        injectionDosage: json['injection_dosage'] == null &&
                json['injectionDosage'] == null
            ? null
            : doubleValue(json['injection_dosage'] ?? json['injectionDosage']),
        factorType: nullableString(json['factor_type'] ?? json['factorType']),
        postInjectionActivity: json['post_injection_activity'] == null &&
                json['postInjectionActivity'] == null
            ? null
            : doubleValue(json['post_injection_activity'] ??
                json['postInjectionActivity']),
        injectionSite:
            nullableString(json['injection_site'] ?? json['injectionSite']),
        bleedingSite:
            nullableString(json['bleeding_site'] ?? json['bleedingSite']),
        bleedingSide:
            nullableString(json['bleeding_side'] ?? json['bleedingSide']),
        notes: nullableString(json['notes']),
        recordedBy: nullableString(json['recorded_by'] ?? json['recordedBy']),
        createdAt: parseDateTime(json['created_at'] ?? json['createdAt']),
      );

  Map<String, dynamic> toJson() => <String, dynamic>{
        'id': id,
        'patient_id': patientId,
        'injection_time': injectionTime?.toIso8601String(),
        'injection_dosage': injectionDosage,
        'factor_type': factorType,
        'post_injection_activity': postInjectionActivity,
        'injection_site': injectionSite,
        'bleeding_site': bleedingSite,
        'bleeding_side': bleedingSide,
        'notes': notes,
      };
}
