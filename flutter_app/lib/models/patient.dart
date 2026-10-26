import 'model_utils.dart';

class Patient {
  const Patient({
    required this.id,
    this.phone = '',
    this.name = '',
    this.gender,
    this.age,
    this.hemophiliaType,
    this.province,
    this.city,
    this.halfLife,
    this.recoveryRate,
    this.inhibitor = false,
    this.baselineActivity,
    this.weight,
    this.registrationDate,
  });

  final int id;
  final String phone;
  final String name;
  final String? gender;
  final int? age;
  final String? hemophiliaType;
  final String? province;
  final String? city;
  final double? halfLife;
  final double? recoveryRate;
  final bool inhibitor;
  final double? baselineActivity;
  final double? weight;
  final DateTime? registrationDate;

  factory Patient.fromJson(Map<String, dynamic> json) => Patient(
        id: intValue(json['id']),
        phone: stringValue(json['phone']),
        name: stringValue(json['name']),
        gender: nullableString(json['gender']),
        age: json['age'] == null ? null : intValue(json['age']),
        hemophiliaType:
            nullableString(json['hemophilia_type'] ?? json['hemophiliaType']),
        province: nullableString(json['province']),
        city: nullableString(json['city']),
        halfLife: json['half_life'] == null && json['halfLife'] == null
            ? null
            : doubleValue(json['half_life'] ?? json['halfLife']),
        recoveryRate:
            json['recovery_rate'] == null && json['recoveryRate'] == null
                ? null
                : doubleValue(json['recovery_rate'] ?? json['recoveryRate']),
        inhibitor: boolValue(json['inhibitor']),
        baselineActivity: json['baseline_activity'] == null &&
                json['baselineActivity'] == null
            ? null
            : doubleValue(
                json['baseline_activity'] ?? json['baselineActivity']),
        weight: json['weight'] == null ? null : doubleValue(json['weight']),
        registrationDate: parseDateTime(
            json['registration_date'] ?? json['registrationDate']),
      );

  Map<String, dynamic> toJson() => <String, dynamic>{
        'id': id,
        'phone': phone,
        'name': name,
        'gender': gender,
        'age': age,
        'hemophilia_type': hemophiliaType,
        'province': province,
        'city': city,
        'half_life': halfLife,
        'recovery_rate': recoveryRate,
        'inhibitor': inhibitor ? 1 : 0,
        'baseline_activity': baselineActivity,
        'weight': weight,
        'registration_date': registrationDate?.toIso8601String(),
      };
}
