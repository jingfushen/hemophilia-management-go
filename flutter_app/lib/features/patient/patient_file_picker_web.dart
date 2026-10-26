// The web picker currently relies on dart:html's stable browser bindings;
// Flutter marks these APIs deprecated while the replacement is still rolling
// out across supported web SDKs.
// ignore_for_file: deprecated_member_use

import 'dart:async';
import 'dart:html' as html;
import 'dart:typed_data';

class PatientPickedFile {
  const PatientPickedFile({required this.name, required this.bytes});

  final String name;
  final Uint8List bytes;
}

Future<List<PatientPickedFile>> pickPatientFiles() async {
  final input = html.FileUploadInputElement()
    ..multiple = true
    ..accept = '.dcm,.dicom,.zip';
  input.click();
  await input.onChange.first;
  final files = input.files;
  if (files == null || files.isEmpty) return <PatientPickedFile>[];

  final picked = <PatientPickedFile>[];
  for (final file in files) {
    final reader = html.FileReader();
    final completer = Completer<void>();
    reader.onLoad.listen((_) => completer.complete());
    reader.onError.listen((_) {
      if (!completer.isCompleted)
        completer.completeError(StateError('无法读取 ${file.name}'));
    });
    reader.readAsArrayBuffer(file);
    await completer.future;
    final result = reader.result;
    if (result is ByteBuffer) {
      picked.add(
          PatientPickedFile(name: file.name, bytes: Uint8List.view(result)));
    }
  }
  return picked;
}

Future<bool> openLegacyPatientViewer({int? patientId, String? batchId}) async {
  final query = <String, String>{
    if (patientId != null && patientId > 0) 'patient_id': '$patientId',
    if (batchId != null && batchId.trim().isNotEmpty)
      'batch_id': batchId.trim(),
  };
  final uri =
      Uri(path: '/医学影像浏览器/', queryParameters: query.isEmpty ? null : query);
  html.window.open(uri.toString(), '_blank');
  return true;
}

Future<bool> openPatientUrl(String url) async {
  html.window.open(url, '_blank');
  return true;
}

Future<bool> openPatientHtml(String htmlDocument) async {
  final blob = html.Blob(<Object>[htmlDocument], 'text/html;charset=utf-8');
  final objectUrl = html.Url.createObjectUrlFromBlob(blob);
  html.window.open(objectUrl, '_blank');
  // Leave the URL available while the new tab loads, then release the blob.
  Timer(const Duration(minutes: 2), () => html.Url.revokeObjectUrl(objectUrl));
  return true;
}
