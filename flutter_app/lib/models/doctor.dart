import 'model_utils.dart';

class Doctor {
  const Doctor({
    required this.id,
    this.phone = '',
    this.name = '',
    this.hospital = '',
    this.department = '',
    this.status = true,
  });

  final int id;
  final String phone;
  final String name;
  final String hospital;
  final String department;
  final bool status;

  factory Doctor.fromJson(Map<String, dynamic> json) => Doctor(
        id: intValue(json['id']),
        phone: stringValue(json['phone']),
        name: stringValue(json['name']),
        hospital: stringValue(json['hospital']),
        department: stringValue(json['department']),
        status: json['status'] == null ? true : boolValue(json['status']),
      );

  Map<String, dynamic> toJson() => <String, dynamic>{
        'id': id,
        'phone': phone,
        'name': name,
        'hospital': hospital,
        'department': department,
        'status': status ? 1 : 0,
      };
}
