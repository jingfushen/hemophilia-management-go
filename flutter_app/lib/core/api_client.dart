import 'dart:async';
import 'dart:convert';

import 'package:http/http.dart' as http;

import 'runtime_origin_stub.dart'
    if (dart.library.html) 'runtime_origin_web.dart';

/// A file held in memory until it is sent through [ApiClient.uploadMultipart].
class ApiFile {
  const ApiFile({
    required this.field,
    required this.filename,
    required this.bytes,
    this.contentType = 'application/octet-stream',
  });

  final String field;
  final String filename;
  final List<int> bytes;
  final String contentType;
}

class ApiEnvelope {
  const ApiEnvelope({
    required this.success,
    required this.message,
    this.data,
    this.statusCode = 200,
    this.raw,
  });

  final bool success;
  final String message;
  final dynamic data;
  final int statusCode;
  final dynamic raw;

  bool get hasData => data != null;

  Map<String, dynamic> get dataMap {
    if (data is Map) return Map<String, dynamic>.from(data);
    return <String, dynamic>{};
  }

  List<dynamic> get dataList =>
      data is List ? List<dynamic>.from(data as List) : <dynamic>[];
}

class ApiException implements Exception {
  const ApiException(this.message, {this.statusCode, this.data});

  final String message;
  final int? statusCode;
  final dynamic data;

  bool get isUnauthorized => statusCode == 401;

  @override
  String toString() => 'ApiException($statusCode): $message';
}

typedef TokenProvider = String? Function();

/// One small transport boundary for all feature APIs.
///
/// Endpoints must use a real path (for example `/api/patient_login.php`).
/// The client adds the browser origin, JSON headers and the current Bearer
/// token consistently, so callers never need to pass credentials in a query.
class ApiClient {
  ApiClient({
    http.Client? httpClient,
    String? baseUrl,
    TokenProvider? tokenProvider,
    FutureOr<void> Function()? onUnauthorized,
  })  : _client = httpClient ?? http.Client(),
        _baseUrl = (baseUrl ?? const String.fromEnvironment('API_BASE_URL'))
            .trim()
            .replaceFirst(RegExp(r'/+$'), ''),
        _tokenProvider = tokenProvider,
        _onUnauthorized = onUnauthorized;

  final http.Client _client;
  final String _baseUrl;
  TokenProvider? _tokenProvider;
  FutureOr<void> Function()? _onUnauthorized;

  void configureSession({
    TokenProvider? tokenProvider,
    FutureOr<void> Function()? onUnauthorized,
  }) {
    _tokenProvider = tokenProvider;
    _onUnauthorized = onUnauthorized;
  }

  Uri resolve(String path) {
    final trimmed = path.trim();
    if (trimmed.isEmpty) throw const ApiException('接口地址不能为空');
    final parsed = Uri.tryParse(trimmed);
    if (parsed != null && parsed.hasScheme) return parsed;

    final relative = trimmed.startsWith('/') ? trimmed : '/$trimmed';
    final root = _baseUrl.isNotEmpty ? _baseUrl : runtimeOrigin;
    if (root.isEmpty) {
      // This branch is useful for injecting a fake HTTP client in tests. A
      // production browser build always has window.location.origin.
      return Uri.parse(relative);
    }
    return Uri.parse(
        '$root${relative.startsWith('/') ? relative : '/$relative'}');
  }

  Future<ApiEnvelope> get(
    String path, {
    Map<String, String>? query,
  }) =>
      _request('GET', path, query: query);

  /// Fetches authenticated text (for example a generated HTML report).
  ///
  /// Unlike [get], the successful response is returned verbatim and is not
  /// interpreted as a `{success, message, data}` envelope. Error statuses
  /// still use the same API error handling and a 401 clears the session.
  Future<String> getText(
    String path, {
    Map<String, String>? query,
  }) async {
    var uri = resolve(path);
    if (query != null && query.isNotEmpty) {
      uri = uri.replace(queryParameters: <String, String>{
        ...uri.queryParameters,
        ...query,
      });
    }
    final headers = <String, String>{
      'Accept': 'text/html, text/plain, */*',
    };
    _addBearer(headers);
    try {
      final response = await _client.send(
        http.Request('GET', uri)..headers.addAll(headers),
      );
      final bytes = await response.stream.toBytes();
      if (response.statusCode == 401) {
        await _notifyUnauthorized();
        throw const ApiException('登录已过期，请重新登录', statusCode: 401);
      }
      if (response.statusCode < 200 || response.statusCode >= 300) {
        throw _errorFromResponse(response.statusCode, bytes);
      }
      return utf8.decode(bytes, allowMalformed: true);
    } on ApiException {
      rethrow;
    } on Object catch (error) {
      throw ApiException('网络请求失败：$error');
    }
  }

  Future<ApiEnvelope> post(
    String path, {
    Map<String, dynamic>? body,
    Map<String, String>? query,
  }) =>
      _request('POST', path, body: body, query: query);

  Future<ApiEnvelope> delete(
    String path, {
    Map<String, dynamic>? body,
    Map<String, String>? query,
  }) =>
      _request('DELETE', path, body: body, query: query);

  Future<ApiEnvelope> _request(
    String method,
    String path, {
    Map<String, dynamic>? body,
    Map<String, String>? query,
  }) async {
    var uri = resolve(path);
    if (query != null && query.isNotEmpty) {
      uri = uri.replace(queryParameters: <String, String>{
        ...uri.queryParameters,
        ...query,
      });
    }
    final headers = <String, String>{
      'Accept': 'application/json',
      'Content-Type': 'application/json; charset=utf-8',
    };
    _addBearer(headers);

    try {
      final request = http.Request(method, uri)
        ..headers.addAll(headers)
        ..body = body == null ? '' : jsonEncode(body);
      final response = await _client.send(request);
      final bytes = await response.stream.toBytes();
      return _parseResponse(response.statusCode, bytes);
    } on ApiException {
      rethrow;
    } on Object catch (error) {
      throw ApiException('网络请求失败：$error');
    }
  }

  Future<ApiEnvelope> uploadMultipart(
    String path, {
    Map<String, String>? fields,
    List<ApiFile> files = const <ApiFile>[],
    String method = 'POST',
  }) async {
    final request = http.MultipartRequest(method, resolve(path));
    request.headers['Accept'] = 'application/json';
    _addBearer(request.headers);
    if (fields != null) request.fields.addAll(fields);
    for (final file in files) {
      request.files.add(http.MultipartFile.fromBytes(
        file.field,
        file.bytes,
        filename: file.filename,
      ));
    }
    try {
      final response = await _client.send(request);
      final bytes = await response.stream.toBytes();
      return _parseResponse(response.statusCode, bytes);
    } on ApiException {
      rethrow;
    } on Object catch (error) {
      throw ApiException('文件上传失败：$error');
    }
  }

  /// Streams SSE `data:` payloads without assuming that each network chunk
  /// is one event. JSON payloads are left as text for the AI feature to parse.
  Stream<String> stream(
    String path, {
    String method = 'POST',
    Map<String, dynamic>? body,
    Map<String, String>? query,
  }) async* {
    var uri = resolve(path);
    if (query != null && query.isNotEmpty) {
      uri = uri.replace(queryParameters: <String, String>{
        ...uri.queryParameters,
        ...query,
      });
    }
    final request = http.Request(method, uri)
      ..headers.addAll(<String, String>{
        'Accept': 'text/event-stream',
        'Cache-Control': 'no-cache',
        'Content-Type': 'application/json; charset=utf-8',
      })
      ..body = body == null ? '' : jsonEncode(body);
    _addBearer(request.headers);

    final response = await _client.send(request);
    if (response.statusCode == 401) {
      await _notifyUnauthorized();
      throw const ApiException('登录已过期，请重新登录', statusCode: 401);
    }
    if (response.statusCode < 200 || response.statusCode >= 300) {
      final bytes = await response.stream.toBytes();
      throw _errorFromResponse(response.statusCode, bytes);
    }

    var buffer = '';
    await for (final chunk in response.stream.transform(utf8.decoder)) {
      buffer += chunk;
      final lines = buffer.split(RegExp(r'\r?\n'));
      buffer = lines.removeLast();
      for (final line in lines) {
        if (!line.startsWith('data:')) continue;
        final value = line.substring(5).trim();
        if (value.isEmpty || value == '[DONE]') continue;
        yield value;
      }
    }
    if (buffer.startsWith('data:')) {
      final value = buffer.substring(5).trim();
      if (value.isNotEmpty && value != '[DONE]') yield value;
    }
  }

  Stream<String> sse(
    String path, {
    Map<String, dynamic>? body,
    Map<String, String>? query,
  }) =>
      stream(path, body: body, query: query);

  void _addBearer(Map<String, String> headers) {
    final token = _tokenProvider?.call()?.trim();
    if (token != null && token.isNotEmpty) {
      headers['Authorization'] = 'Bearer $token';
    }
  }

  Future<void> _notifyUnauthorized() async {
    final callback = _onUnauthorized;
    if (callback != null) await callback();
  }

  ApiEnvelope _parseResponse(int statusCode, List<int> bytes) {
    final rawText = utf8.decode(bytes, allowMalformed: true);
    dynamic decoded;
    if (rawText.trim().isNotEmpty) {
      try {
        decoded = jsonDecode(rawText);
      } on FormatException {
        decoded = rawText;
      }
    }
    if (statusCode == 401) {
      unawaited(_notifyUnauthorized());
      throw const ApiException('登录已过期，请重新登录', statusCode: 401);
    }
    if (statusCode < 200 || statusCode >= 300) {
      throw _errorFromDecoded(statusCode, decoded);
    }

    final envelope = _envelopeFromDecoded(statusCode, decoded);
    if (!envelope.success) {
      throw ApiException(
        envelope.message.isEmpty ? '请求未成功' : envelope.message,
        statusCode: statusCode,
        data: envelope.data,
      );
    }
    return envelope;
  }

  ApiEnvelope _envelopeFromDecoded(int statusCode, dynamic decoded) {
    if (decoded is Map) {
      final map = Map<String, dynamic>.from(decoded);
      final successValue = map['success'];
      final success = successValue is bool
          ? successValue
          : successValue == 1 || successValue == '1' || successValue == 'true';
      final message = '${map['message'] ?? ''}';
      return ApiEnvelope(
        success: map.containsKey('success') ? success : true,
        message: message,
        data: map.containsKey('data') ? map['data'] : map,
        statusCode: statusCode,
        raw: decoded,
      );
    }
    return ApiEnvelope(
      success: true,
      message: '',
      data: decoded,
      statusCode: statusCode,
      raw: decoded,
    );
  }

  ApiException _errorFromResponse(int statusCode, List<int> bytes) {
    dynamic decoded;
    final text = utf8.decode(bytes, allowMalformed: true);
    try {
      decoded = jsonDecode(text);
    } on FormatException {
      decoded = text;
    }
    return _errorFromDecoded(statusCode, decoded);
  }

  ApiException _errorFromDecoded(int statusCode, dynamic decoded) {
    if (decoded is Map) {
      final map = Map<String, dynamic>.from(decoded);
      final message = map['message'] ?? map['error'] ?? '请求失败';
      return ApiException('$message',
          statusCode: statusCode, data: map['data']);
    }
    return ApiException(
      decoded is String && decoded.isNotEmpty ? decoded : '请求失败',
      statusCode: statusCode,
      data: decoded,
    );
  }

  void close() => _client.close();
}
