import 'dart:typed_data';

class PatientPickedFile {
  const PatientPickedFile({required this.name, required this.bytes});

  final String name;
  final Uint8List bytes;
}

Future<List<PatientPickedFile>> pickPatientFiles() async =>
    throw UnsupportedError('当前平台暂不支持文件选择，请使用 Web 浏览器上传');

Future<bool> openLegacyPatientViewer({int? patientId, String? batchId}) async =>
    false;

Future<bool> openPatientUrl(String url) async => false;

Future<bool> openPatientHtml(String html) async => false;
