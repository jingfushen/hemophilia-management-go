import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

import 'package:hemophilia_care/core/api_client.dart';

void main() {
  test('handles envelopes with missing, null and array data', () async {
    final cases = <String, void Function(ApiEnvelope)>{
      '{"success":true,"message":"ok"}': (envelope) {
        // An unwrapped object remains available through dataMap for APIs
        // whose successful response omits a data property.
        expect(envelope.hasData, isTrue);
        expect(envelope.dataMap['success'], isTrue);
        expect(envelope.dataList, isEmpty);
      },
      '{"success":true,"data":null}': (envelope) {
        expect(envelope.hasData, isFalse);
        expect(envelope.dataMap, isEmpty);
        expect(envelope.dataList, isEmpty);
      },
      '{"success":true,"data":[1,"two",null]}': (envelope) {
        expect(envelope.hasData, isTrue);
        expect(envelope.dataMap, isEmpty);
        expect(envelope.dataList, <dynamic>[1, 'two', null]);
      },
    };

    for (final entry in cases.entries) {
      final client = ApiClient(
        baseUrl: 'https://api.example.test',
        httpClient: MockClient((request) async {
          expect(request.method, 'GET');
          return http.Response(entry.key, 200);
        }),
      );
      final envelope = await client.get('/api/envelope');
      expect(envelope.success, isTrue);
      entry.value(envelope);
      client.close();
    }
  });

  test('adds a Bearer token and preserves query parameters', () async {
    late http.BaseRequest seenRequest;
    final client = ApiClient(
      baseUrl: 'https://api.example.test/root',
      tokenProvider: () => '  token-123  ',
      httpClient: MockClient((request) async {
        seenRequest = request;
        return http.Response('{"success":true,"data":{}}', 200);
      }),
    );

    await client.get(
      '/api/patients',
      query: <String, String>{'patient_id': '7', 'page': '2'},
    );

    expect(seenRequest.url.path, '/root/api/patients');
    expect(seenRequest.url.queryParameters, <String, String>{
      'patient_id': '7',
      'page': '2',
    });
    expect(seenRequest.headers['authorization'], 'Bearer token-123');
    expect(seenRequest.headers['accept'], 'application/json');
    expect(seenRequest.headers['content-type'], contains('application/json'));
    client.close();
  });

  test('getText adds Bearer, merges path/query parameters and decodes UTF-8',
      () async {
    late http.BaseRequest seenRequest;
    const expectedText = '报告内容：患者活动度正常';
    final client = ApiClient(
      baseUrl: 'https://api.example.test',
      tokenProvider: () => '  report-token  ',
      httpClient: MockClient((request) async {
        seenRequest = request;
        return http.Response.bytes(
          utf8.encode(expectedText),
          200,
          headers: <String, String>{
            'content-type': 'text/html; charset=utf-8',
          },
        );
      }),
    );

    final text = await client.getText(
      '/reports/activity.html?existing=from-path&shared=from-path',
      query: <String, String>{'new': '值', 'shared': 'from-query'},
    );

    expect(text, expectedText);
    expect(seenRequest.method, 'GET');
    expect(seenRequest.url.path, '/reports/activity.html');
    expect(seenRequest.url.queryParameters, <String, String>{
      'existing': 'from-path',
      'shared': 'from-query',
      'new': '值',
    });
    expect(seenRequest.headers['authorization'], 'Bearer report-token');
    expect(seenRequest.headers['accept'], 'text/html, text/plain, */*');
    client.close();
  });

  test('getText notifies unauthorized and throws ApiException for 401',
      () async {
    var unauthorizedCalls = 0;
    final client = ApiClient(
      baseUrl: 'https://api.example.test',
      onUnauthorized: () {
        unauthorizedCalls += 1;
      },
      httpClient: MockClient((request) async => http.Response(
            '{"message":"expired"}',
            401,
          )),
    );

    await expectLater(
      client.getText('/reports/private.html'),
      throwsA(
        isA<ApiException>()
            .having((error) => error.statusCode, 'statusCode', 401)
            .having((error) => error.isUnauthorized, 'isUnauthorized', isTrue),
      ),
    );
    expect(unauthorizedCalls, 1);
    client.close();
  });

  test('getText parses a non-2xx JSON error into ApiException', () async {
    final client = ApiClient(
      baseUrl: 'https://api.example.test',
      httpClient: MockClient((request) async => http.Response(
            '{"error":"report not found","data":{"report_id":"r1"}}',
            404,
          )),
    );

    await expectLater(
      client.getText('/reports/missing.html'),
      throwsA(
        isA<ApiException>()
            .having((error) => error.statusCode, 'statusCode', 404)
            .having((error) => error.message, 'message', 'report not found')
            .having((error) => error.data, 'data', <String, dynamic>{
          'report_id': 'r1',
        }),
      ),
    );
    client.close();
  });

  test('turns a non-2xx JSON response into an ApiException', () async {
    final client = ApiClient(
      baseUrl: 'https://api.example.test',
      httpClient: MockClient((request) async => http.Response(
            '{"message":"validation failed","data":{"field":"phone"}}',
            422,
          )),
    );

    await expectLater(
      client.get('/api/validate'),
      throwsA(
        isA<ApiException>()
            .having((error) => error.statusCode, 'statusCode', 422)
            .having((error) => error.message, 'message', 'validation failed')
            .having((error) => error.data, 'data', <String, dynamic>{
          'field': 'phone',
        }),
      ),
    );
    client.close();
  });

  test('notifies the unauthorized callback for a 401 response', () async {
    var unauthorizedCalls = 0;
    final client = ApiClient(
      baseUrl: 'https://api.example.test',
      onUnauthorized: () {
        unauthorizedCalls += 1;
      },
      httpClient: MockClient((request) async => http.Response(
            '{"message":"expired"}',
            401,
          )),
    );

    await expectLater(
      client.get('/api/private'),
      throwsA(
        isA<ApiException>()
            .having((error) => error.statusCode, 'statusCode', 401)
            .having((error) => error.isUnauthorized, 'isUnauthorized', isTrue),
      ),
    );
    // _parseResponse deliberately schedules this notification without
    // delaying the response error; allow that microtask to run.
    await Future<void>.delayed(Duration.zero);
    expect(unauthorizedCalls, 1);
    client.close();
  });

  test('streams split SSE token/error payloads and ignores the done marker',
      () async {
    late http.BaseRequest seenRequest;
    var seenBody = '';
    final chunks = <String>[
      'data: {"token":"hel',
      'lo"}\r\n\r\ndata: {"token":"world"}\n',
      '\ndata: [DONE]\n\ndata: {"error":"bad"}\n',
    ];
    final client = ApiClient(
      baseUrl: 'https://api.example.test',
      tokenProvider: () => 'stream-token',
      httpClient: MockClient.streaming((request, bodyStream) async {
        seenRequest = request;
        seenBody = utf8.decode(await bodyStream.toBytes());
        return http.StreamedResponse(
          Stream<List<int>>.fromIterable(
            chunks.map((chunk) => utf8.encode(chunk)),
          ),
          200,
          headers: <String, String>{'content-type': 'text/event-stream'},
        );
      }),
    );

    final values = await client.stream(
      '/api/ai',
      query: <String, String>{'patient_id': '7'},
      body: <String, dynamic>{'prompt': 'summary'},
    ).toList();

    expect(values, <String>[
      '{"token":"hello"}',
      '{"token":"world"}',
      '{"error":"bad"}',
    ]);
    expect(seenRequest.method, 'POST');
    expect(seenRequest.url.queryParameters['patient_id'], '7');
    expect(seenRequest.headers['authorization'], 'Bearer stream-token');
    expect(seenRequest.headers['accept'], 'text/event-stream');
    expect(seenRequest.headers['cache-control'], 'no-cache');
    expect(
      jsonDecode(seenBody),
      <String, dynamic>{'prompt': 'summary'},
    );
    client.close();
  });
}
