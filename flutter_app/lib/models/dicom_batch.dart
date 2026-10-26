import 'model_utils.dart';

class DicomFile {
  const DicomFile({
    required this.id,
    this.fileName = '',
    this.fileSize = 0,
    this.fileSizeFormatted = '',
    this.fileType = '',
    this.modality = '',
    this.patientName,
    this.studyDate,
    this.studyDescription,
    this.downloadUrl,
    this.previewUrl,
  });

  final int id;
  final String fileName;
  final int fileSize;
  final String fileSizeFormatted;
  final String fileType;
  final String modality;
  final String? patientName;
  final String? studyDate;
  final String? studyDescription;
  final String? downloadUrl;
  final String? previewUrl;

  factory DicomFile.fromJson(Map<String, dynamic> json) => DicomFile(
        id: intValue(json['id']),
        fileName: stringValue(json['file_name'] ?? json['fileName']),
        fileSize: intValue(json['file_size'] ?? json['fileSize']),
        fileSizeFormatted: stringValue(
            json['file_size_formatted'] ?? json['fileSizeFormatted']),
        fileType: stringValue(json['file_type'] ?? json['fileType']),
        modality: stringValue(json['modality']),
        patientName:
            nullableString(json['patient_name_dicom'] ?? json['patientName']),
        studyDate: nullableString(json['study_date'] ?? json['studyDate']),
        studyDescription: nullableString(
            json['study_description'] ?? json['studyDescription']),
        downloadUrl: nullableString(
            json['download_url'] ?? json['file_url'] ?? json['downloadUrl']),
        previewUrl: nullableString(json['preview_url'] ?? json['previewUrl']),
      );
}

class DicomBatch {
  const DicomBatch({
    required this.id,
    this.folderName = '',
    this.fileCount = 0,
    this.totalSize = 0,
    this.totalSizeFormatted = '',
    this.modality = '',
    this.studyDate,
    this.studyDescription,
    this.institutionName,
    this.notes,
    this.uploadTime,
    this.files = const <DicomFile>[],
  });

  final String id;
  final String folderName;
  final int fileCount;
  final int totalSize;
  final String totalSizeFormatted;
  final String modality;
  final String? studyDate;
  final String? studyDescription;
  final String? institutionName;
  final String? notes;
  final DateTime? uploadTime;
  final List<DicomFile> files;

  factory DicomBatch.fromJson(Map<String, dynamic> json) => DicomBatch(
        id: stringValue(
            json['batch_id'] ?? json['upload_batch_id'] ?? json['id']),
        folderName: stringValue(json['folder_name'] ?? json['folderName']),
        fileCount: intValue(json['file_count'] ?? json['fileCount']),
        totalSize: intValue(json['total_size'] ?? json['totalSize']),
        totalSizeFormatted: stringValue(
            json['total_size_formatted'] ?? json['totalSizeFormatted']),
        modality: stringValue(json['modality']),
        studyDate: nullableString(json['study_date'] ?? json['studyDate']),
        studyDescription: nullableString(
            json['study_description'] ?? json['studyDescription']),
        institutionName:
            nullableString(json['institution_name'] ?? json['institutionName']),
        notes: nullableString(json['notes']),
        uploadTime: parseDateTime(json['upload_time'] ?? json['uploadTime']),
        files: mapListValue(json['files'] ?? json['preview_files'])
            .map(DicomFile.fromJson)
            .toList(growable: false),
      );
}
