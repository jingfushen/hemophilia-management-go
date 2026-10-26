import 'package:flutter_test/flutter_test.dart';

import 'package:hemophilia_care/models/dicom_batch.dart';
import 'package:hemophilia_care/models/injection_record.dart';
import 'package:hemophilia_care/models/medical_message.dart';
import 'package:hemophilia_care/models/patient.dart';

void main() {
  group('Patient.fromJson', () {
    test('accepts numeric, string and null fields', () {
      final patient = Patient.fromJson(<String, dynamic>{
        'id': '42',
        'phone': 13800138000,
        'name': null,
        'gender': null,
        'age': 16.0,
        'hemophilia_type': null,
        'half_life': '12',
        'recovery_rate': 2.5,
        'inhibitor': 'true',
        'baseline_activity': '1.5',
        'weight': null,
        'registration_date': null,
      });

      expect(patient.id, 42);
      expect(patient.phone, '13800138000');
      expect(patient.name, '');
      expect(patient.gender, isNull);
      expect(patient.age, 16);
      expect(patient.halfLife, 12);
      expect(patient.recoveryRate, 2.5);
      expect(patient.inhibitor, isTrue);
      expect(patient.baselineActivity, 1.5);
      expect(patient.weight, isNull);
      expect(patient.registrationDate, isNull);
    });
  });

  group('InjectionRecord.fromJson', () {
    test('coerces num/string values and keeps nullable metadata nullable', () {
      final record = InjectionRecord.fromJson(<String, dynamic>{
        'id': '9',
        'patient_id': 4.0,
        'patient_name': null,
        'injection_time': '2024-01-01T00:00:00Z',
        'injection_dosage': '250',
        'factor_type': 8,
        'post_injection_activity': 95,
        'injection_site': null,
        'bleeding_site': 'knee',
        'bleeding_side': null,
        'notes': null,
        'recorded_by': 'nurse',
        'created_at': null,
      });

      expect(record.id, 9);
      expect(record.patientId, 4);
      expect(record.patientName, isNull);
      expect(record.injectionTime, isA<DateTime>());
      expect(record.injectionDosage, 250);
      expect(record.factorType, '8');
      expect(record.postInjectionActivity, 95);
      expect(record.injectionSite, isNull);
      expect(record.bleedingSite, 'knee');
      expect(record.bleedingSide, isNull);
      expect(record.notes, isNull);
      expect(record.recordedBy, 'nurse');
      expect(record.createdAt, isNull);
    });
  });

  group('MedicalMessage.fromJson', () {
    test('parses image arrays with mixed values and allows a null reply', () {
      final message = MedicalMessage.fromJson(<String, dynamic>{
        'id': '17',
        'patient_id': '8',
        'patient_name': 123,
        'phone': null,
        'age': 11.0,
        'province': null,
        'city': null,
        'antibody': null,
        'department': null,
        'medical_insurance_type': null,
        'content': 456,
        'images': <dynamic>['/image-a.jpg', 42, null, ''],
        'dicom_batch_id': null,
        'status': null,
        'created_at': null,
        'updated_at': null,
        'reply': null,
      });

      expect(message.id, 17);
      expect(message.patientId, 8);
      expect(message.patientName, '123');
      expect(message.phone, '');
      expect(message.age, 11);
      expect(message.province, '');
      expect(message.content, '456');
      expect(message.images, <String>['/image-a.jpg', '42']);
      expect(message.dicomBatchId, isNull);
      expect(message.status, '');
      expect(message.reply, isNull);
    });

    test('parses an optional reply and its num/string fields', () {
      final message = MedicalMessage.fromJson(<String, dynamic>{
        'id': 18,
        'images': null,
        'reply': <String, dynamic>{
          'id': '3',
          'content': 99,
          'doctor_name': null,
          'doctor_hospital': 'City Hospital',
          'created_at': null,
        },
      });

      expect(message.images, isEmpty);
      expect(message.reply, isNotNull);
      expect(message.reply!.id, 3);
      expect(message.reply!.content, '99');
      expect(message.reply!.doctorName, '');
      expect(message.reply!.doctorHospital, 'City Hospital');
      expect(message.reply!.createdAt, isNull);
    });
  });

  group('DicomBatch.fromJson', () {
    test('parses a batch and nested files from num/string/null values', () {
      final batch = DicomBatch.fromJson(<String, dynamic>{
        'batch_id': 123,
        'folder_name': null,
        'file_count': '1',
        'total_size': 1024.0,
        'total_size_formatted': null,
        'modality': 'MR',
        'study_date': null,
        'study_description': 'Knee',
        'institution_name': null,
        'notes': null,
        'upload_time': null,
        'files': <dynamic>[
          <String, dynamic>{
            'id': '2',
            'file_name': null,
            'file_size': '1024',
            'file_size_formatted': '1 KB',
            'file_type': null,
            'modality': 'MR',
            'patient_name_dicom': null,
            'study_date': null,
            'study_description': null,
            'download_url': null,
            'preview_url': null,
          },
          'malformed-file-entry',
        ],
      });

      expect(batch.id, '123');
      expect(batch.folderName, '');
      expect(batch.fileCount, 1);
      expect(batch.totalSize, 1024);
      expect(batch.totalSizeFormatted, '');
      expect(batch.modality, 'MR');
      expect(batch.studyDate, isNull);
      expect(batch.studyDescription, 'Knee');
      expect(batch.institutionName, isNull);
      expect(batch.uploadTime, isNull);
      expect(batch.files, hasLength(1));
      expect(batch.files.single.id, 2);
      expect(batch.files.single.fileName, '');
      expect(batch.files.single.fileSize, 1024);
      expect(batch.files.single.fileSizeFormatted, '1 KB');
      expect(batch.files.single.fileType, '');
      expect(batch.files.single.downloadUrl, isNull);
    });

    test('maps DICOM objects nested under a data.batches response', () {
      final payload = <String, dynamic>{
        'data': <String, dynamic>{
          'batches': <dynamic>[
            <String, dynamic>{
              'id': 'batch-a',
              'file_count': '0',
              'preview_files': <dynamic>[],
            },
            <String, dynamic>{
              'upload_batch_id': 55,
              'files': <dynamic>[
                <String, dynamic>{'id': 7, 'file_size': null},
              ],
            },
          ],
          'total': '2',
        },
      };
      final data = payload['data'] as Map<String, dynamic>;
      final batches = (data['batches'] as List)
          .whereType<Map>()
          .map((value) => DicomBatch.fromJson(
                Map<String, dynamic>.from(value),
              ))
          .toList(growable: false);

      expect(batches, hasLength(2));
      expect(batches[0].id, 'batch-a');
      expect(batches[0].files, isEmpty);
      expect(batches[1].id, '55');
      expect(batches[1].files, hasLength(1));
      expect(batches[1].files.single.id, 7);
      expect(batches[1].files.single.fileSize, 0);
    });
  });
}
