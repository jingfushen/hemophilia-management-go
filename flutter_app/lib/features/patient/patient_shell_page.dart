import 'dart:async';
import 'dart:convert';

import 'package:flutter/material.dart';

import '../../core/api_client.dart';
import '../../core/app_controller.dart';
import '../../core/app_theme.dart';
import '../../models/models.dart';
import '../../shared/widgets.dart';
import 'patient_activity.dart';
import 'patient_file_picker.dart';

/// The responsive patient workspace. All patient API calls are kept behind
/// AppController's authenticated ApiClient; credentials are never put in a
/// URL (including the legacy DICOM viewer and the report link).
class PatientShellPage extends StatefulWidget {
  const PatientShellPage({super.key});

  @override
  State<PatientShellPage> createState() => _PatientShellPageState();
}

class _PatientShellPageState extends State<PatientShellPage> {
  static const _sections = <_PatientSection>[
    _PatientSection('概览', Icons.dashboard_rounded),
    _PatientSection('活性 / 注射', Icons.vaccines_rounded),
    _PatientSection('个人资料', Icons.person_outline_rounded),
    _PatientSection('留言', Icons.forum_outlined),
    _PatientSection('影像批次', Icons.image_search_rounded),
    _PatientSection('AI 助手', Icons.auto_awesome_rounded),
  ];

  int _selectedIndex = 0;
  bool _loading = true;
  bool _redirectScheduled = false;
  Patient? _profile;
  List<InjectionRecord> _injections = <InjectionRecord>[];
  List<MedicalMessage> _messages = <MedicalMessage>[];
  List<DicomBatch> _batches = <DicomBatch>[];
  int _dicomTotal = 0;
  int _dicomPageNumber = 1;
  int _dicomTotalPages = 1;
  final Map<String, String> _sectionErrors = <String, String>{};

  final _profileFormKey = GlobalKey<FormState>();
  final _profileName = TextEditingController();
  final _profileAge = TextEditingController();
  final _profileProvince = TextEditingController();
  final _profileCity = TextEditingController();
  final _profileWeight = TextEditingController();
  final _profileHalfLife = TextEditingController();
  final _profileRecovery = TextEditingController();
  final _profileBaseline = TextEditingController();
  String _profileGender = '男';
  bool _profileInhibitor = false;
  bool _profileSaving = false;

  bool _aiLoaded = false;
  bool _aiLoading = false;
  bool _aiSending = false;
  String? _aiError;
  Map<String, dynamic>? _aiData;
  final _aiComposer = TextEditingController();
  final List<Map<String, String>> _conversation = <Map<String, String>>[];

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) => _loadWorkspace());
  }

  @override
  void dispose() {
    for (final controller in <TextEditingController>[
      _profileName,
      _profileAge,
      _profileProvince,
      _profileCity,
      _profileWeight,
      _profileHalfLife,
      _profileRecovery,
      _profileBaseline,
      _aiComposer,
    ]) {
      controller.dispose();
    }
    super.dispose();
  }

  int get _patientId {
    final controller = AppController.of(context);
    final fromModel = controller.patient?.id ?? 0;
    if (fromModel > 0) return fromModel;
    final profile = controller.session?.profile ?? const <String, dynamic>{};
    return int.tryParse('${profile['id'] ?? profile['patient_id'] ?? ''}') ?? 0;
  }

  Future<void> _loadWorkspace() async {
    if (!mounted) return;
    setState(() => _loading = true);
    await Future.wait<void>(<Future<void>>[
      _loadProfile(),
      _loadInjections(),
      _loadMessages(),
      _loadDicom(),
    ]);
    if (mounted) setState(() => _loading = false);
  }

  Future<void> _loadProfile() async {
    final controller = AppController.of(context);
    final fallback = controller.patient;
    if (fallback != null && mounted) {
      setState(() {
        _profile = fallback;
        _syncProfileForm(fallback);
      });
    }
    try {
      final response = await controller.api.get(
        '/api/get_patient_info.php',
        query: <String, String>{'patient_id': '$_patientId'},
      );
      final data = _asMap(response.data);
      final profile = Patient.fromJson(data);
      if (!mounted) return;
      setState(() {
        _profile = profile;
        _syncProfileForm(profile);
        _sectionErrors.remove('profile');
      });
    } on Object catch (error) {
      _setSectionError('profile', _readableError(error));
    }
  }

  Future<void> _loadInjections() async {
    try {
      final response = await AppController.of(context).api.get(
        '/api/get_injection_records.php',
        query: <String, String>{'patient_id': '$_patientId'},
      );
      final records =
          _asList(response.data, const <String>['records', 'injections'])
              .map(InjectionRecord.fromJson)
              .toList();
      records.sort(_compareInjectionDescending);
      if (!mounted) return;
      setState(() {
        _injections = records;
        _sectionErrors.remove('injections');
      });
    } on Object catch (error) {
      _setSectionError('injections', _readableError(error));
    }
  }

  Future<void> _loadMessages() async {
    try {
      final response = await AppController.of(context).api.get(
        '/api/get_patient_messages.php',
        query: <String, String>{'patient_id': '$_patientId'},
      );
      final messages = _asList(response.data, const <String>['messages'])
          .map(MedicalMessage.fromJson)
          .toList();
      messages.sort((a, b) => (b.createdAt ??
              DateTime.fromMillisecondsSinceEpoch(0))
          .compareTo(a.createdAt ?? DateTime.fromMillisecondsSinceEpoch(0)));
      if (!mounted) return;
      setState(() {
        _messages = messages;
        _sectionErrors.remove('messages');
      });
    } on Object catch (error) {
      _setSectionError('messages', _readableError(error));
    }
  }

  Future<void> _loadDicom({int page = 1}) async {
    try {
      final response = await AppController.of(context).api.get(
        '/api/get_patient_dicom.php',
        query: <String, String>{
          'patient_id': '$_patientId',
          'page': '$page',
          'limit': '10',
        },
      );
      final data = _asMap(response.data);
      final batches = _asList(data['batches'], const <String>[])
          .map(DicomBatch.fromJson)
          .toList();
      final total = _asInt(data['total']);
      final totalPages = _asInt(data['total_pages'],
          fallback: total == 0 ? 1 : (total / 10).ceil());
      if (!mounted) return;
      setState(() {
        _batches = batches;
        _dicomTotal = total;
        _dicomPageNumber = page;
        _dicomTotalPages = totalPages < 1 ? 1 : totalPages;
        _sectionErrors.remove('dicom');
      });
    } on Object catch (error) {
      _setSectionError('dicom', _readableError(error));
    }
  }

  Future<void> _loadAi() async {
    if (_aiLoading || _aiLoaded) return;
    setState(() {
      _aiLoading = true;
      _aiError = null;
    });
    try {
      final response = await AppController.of(context).api.get(
        '/api/get_patient_ai_data.php',
        query: <String, String>{'patient_id': '$_patientId'},
      );
      if (!mounted) return;
      setState(() {
        _aiData = _asMap(response.data);
        _aiLoaded = true;
      });
    } on Object catch (error) {
      if (mounted) setState(() => _aiError = _readableError(error));
    } finally {
      if (mounted) setState(() => _aiLoading = false);
    }
  }

  void _setSectionError(String section, String error) {
    if (mounted) setState(() => _sectionErrors[section] = error);
  }

  void _syncProfileForm(Patient profile) {
    _profileName.text = profile.name;
    _profileAge.text = profile.age?.toString() ?? '';
    _profileProvince.text = profile.province ?? '';
    _profileCity.text = profile.city ?? '';
    _profileWeight.text = profile.weight?.toString() ?? '';
    _profileHalfLife.text = profile.halfLife?.toString() ?? '';
    _profileRecovery.text = profile.recoveryRate?.toString() ?? '';
    _profileBaseline.text = profile.baselineActivity?.toString() ?? '';
    _profileGender =
        profile.gender == 'female' || profile.gender == '女' ? '女' : '男';
    _profileInhibitor = profile.inhibitor;
  }

  int _compareInjectionDescending(InjectionRecord a, InjectionRecord b) {
    final aDate = a.injectionTime ?? DateTime.fromMillisecondsSinceEpoch(0);
    final bDate = b.injectionTime ?? DateTime.fromMillisecondsSinceEpoch(0);
    return bDate.compareTo(aDate);
  }

  String _readableError(Object error) {
    if (error is ApiException) return error.message;
    return '网络暂时不可用，请稍后重试';
  }

  Map<String, dynamic> _asMap(dynamic value) {
    if (value is Map) return Map<String, dynamic>.from(value);
    return <String, dynamic>{};
  }

  List<Map<String, dynamic>> _asList(dynamic value, List<String> mapKeys) {
    if (value is List) return value.whereType<Map>().map(_asMap).toList();
    if (value is Map) {
      final map = _asMap(value);
      for (final key in mapKeys) {
        if (map[key] is List)
          return (map[key] as List).whereType<Map>().map(_asMap).toList();
      }
    }
    return <Map<String, dynamic>>[];
  }

  int _asInt(dynamic value, {int fallback = 0}) {
    if (value is num) return value.toInt();
    return int.tryParse('$value') ?? fallback;
  }

  @override
  Widget build(BuildContext context) {
    final controller = AppController.of(context);
    // The route guard protects normal navigation; this second guard also
    // handles an in-flight 401 that clears the session while this widget is
    // mounted. Do not build any profile or record widgets after that point.
    if (!controller.canAccess('patient')) {
      if (!_redirectScheduled) {
        _redirectScheduled = true;
        WidgetsBinding.instance.addPostFrameCallback((_) {
          if (!mounted) return;
          Navigator.pushNamedAndRemoveUntil(
              context, '/auth/patient/login', (_) => false);
        });
      }
      return const Scaffold(body: LoadingView(label: '正在验证登录状态…'));
    }
    final compact = MediaQuery.sizeOf(context).width < 860;
    return Scaffold(
      appBar: AppBar(
        title: Row(
          mainAxisSize: MainAxisSize.min,
          children: <Widget>[
            const Icon(Icons.health_and_safety_rounded, color: AppTheme.teal),
            const SizedBox(width: 10),
            Text(compact ? '患者服务' : '患者服务工作台'),
          ],
        ),
        actions: <Widget>[
          if (!compact)
            Text('你好，${_profile?.name ?? controller.patient?.name ?? '患者'}',
                style: const TextStyle(color: Colors.black54)),
          IconButton(
            tooltip: '退出登录',
            icon: const Icon(Icons.logout_rounded),
            onPressed: _logout,
          ),
          const SizedBox(width: 8),
        ],
      ),
      body: _loading && _profile == null
          ? const LoadingView(label: '正在加载患者数据…')
          : compact
              ? _compactLayout()
              : _wideLayout(),
    );
  }

  Widget _wideLayout() => Row(
        children: <Widget>[
          NavigationRail(
            selectedIndex: _selectedIndex,
            onDestinationSelected: _selectSection,
            labelType: NavigationRailLabelType.all,
            leading: const Padding(
                padding: EdgeInsets.only(bottom: 22),
                child: Icon(Icons.favorite_rounded, color: AppTheme.coral)),
            destinations: _sections
                .map((item) => NavigationRailDestination(
                    icon: Icon(item.icon), label: Text(item.label)))
                .toList(),
          ),
          const VerticalDivider(width: 1),
          Expanded(child: _selectedPage()),
        ],
      );

  Widget _compactLayout() => Column(
        children: <Widget>[
          Expanded(child: _selectedPage()),
          NavigationBar(
            selectedIndex: _selectedIndex,
            onDestinationSelected: _selectSection,
            destinations: _sections
                .map((item) => NavigationDestination(
                    icon: Icon(item.icon), label: item.label))
                .toList(),
          ),
        ],
      );

  void _selectSection(int index) {
    setState(() => _selectedIndex = index);
    if (index == 5) unawaited(_loadAi());
  }

  Widget _selectedPage() {
    switch (_selectedIndex) {
      case 1:
        return _activityPage();
      case 2:
        return _profilePage();
      case 3:
        return _messagesPage();
      case 4:
        return _dicomPage();
      case 5:
        return _assistantPage();
      default:
        return _overviewPage();
    }
  }

  Widget _page(Widget child) =>
      SingleChildScrollView(child: AdaptivePagePadding(child: child));

  Future<void> _logout() async {
    await AppController.of(context).clearSession();
    if (!mounted) return;
    Navigator.pushNamedAndRemoveUntil(context, '/', (_) => false);
  }

  Widget _overviewPage() {
    final current = _currentActivity;
    final pending =
        _messages.where((message) => message.status == 'pending').length;
    return _page(Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        SectionTitle(
          title: '今天的健康概览',
          subtitle: '记录、活性和沟通都集中在这里。',
          action: IconButton(
              onPressed: _loadWorkspace,
              tooltip: '刷新',
              icon: const Icon(Icons.refresh_rounded)),
        ),
        const SizedBox(height: 20),
        if (_sectionErrors.isNotEmpty) _errorSummary(),
        Wrap(
          spacing: 14,
          runSpacing: 14,
          children: <Widget>[
            _metricCard(
                '当前活性',
                current == null ? '暂无数据' : '${_number(current)}%',
                activityRiskLabel(current),
                Icons.water_drop_outlined,
                _riskColor(current)),
            _metricCard(
                '最近注射',
                _injections.isEmpty
                    ? '暂无记录'
                    : _shortDate(_latestInjection?.injectionTime),
                _latestInjection?.factorType == null
                    ? '请补充治疗记录'
                    : 'F${_latestInjection!.factorType}',
                Icons.vaccines_outlined,
                AppTheme.teal),
            _metricCard(
                '待回复留言',
                '$pending 条',
                pending == 0 ? '暂无待处理咨询' : '医生回复后会显示',
                Icons.forum_outlined,
                pending == 0 ? AppTheme.teal : AppTheme.coral),
          ],
        ),
        const SizedBox(height: 24),
        MedicalCard(child: _overviewActivityCard(current)),
        const SizedBox(height: 16),
        MedicalCard(child: _overviewActions()),
      ],
    ));
  }

  Widget _errorSummary() => MedicalCard(
        color: const Color(0xfffff5f3),
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            const Icon(Icons.info_outline_rounded, color: AppTheme.coral),
            const SizedBox(width: 12),
            Expanded(
                child: Text(_sectionErrors.entries
                    .map(
                        (entry) => '${_sectionLabel(entry.key)}：${entry.value}')
                    .join('\n'))),
          ],
        ),
      );

  String _sectionLabel(String key) =>
      <String, String>{
        'profile': '个人资料',
        'injections': '注射记录',
        'messages': '留言',
        'dicom': '影像批次',
      }[key] ??
      key;

  Widget _metricCard(String title, String value, String detail, IconData icon,
          Color color) =>
      SizedBox(
        width: 230,
        child: MedicalCard(
          padding: const EdgeInsets.all(18),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Row(children: <Widget>[
                Icon(icon, color: color),
                const SizedBox(width: 8),
                Text(title, style: const TextStyle(color: Colors.black54))
              ]),
              const SizedBox(height: 14),
              Text(value,
                  style: const TextStyle(
                      fontSize: 24,
                      fontWeight: FontWeight.w800,
                      color: AppTheme.ink)),
              const SizedBox(height: 4),
              Text(detail,
                  style: TextStyle(
                      color: color, fontSize: 12, fontWeight: FontWeight.w600)),
            ],
          ),
        ),
      );

  Widget _overviewActivityCard(double? current) => Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          SectionTitle(
              title: '活性状态',
              subtitle:
                  current == null ? '需要半衰期和最近注射数据后才能估算。' : '根据最近一次注射和你的半衰期估算。'),
          const SizedBox(height: 16),
          if (current == null)
            const Text('暂时没有足够信息计算当前活性。',
                style: TextStyle(color: Colors.black54))
          else ...<Widget>[
            Row(children: <Widget>[
              Expanded(
                  child: ClipRRect(
                      borderRadius: BorderRadius.circular(99),
                      child: LinearProgressIndicator(
                          value: (current / 100).clamp(0, 1),
                          minHeight: 13,
                          color: _riskColor(current)))),
              const SizedBox(width: 14),
              StatusChip(
                  label: activityRiskLabel(current),
                  color: _riskColor(current)),
            ]),
            const SizedBox(height: 10),
            Text('当前估算 ${_number(current)}%，实际治疗请以医生判断为准。',
                style: const TextStyle(color: Colors.black54)),
          ],
        ],
      );

  Widget _overviewActions() => Wrap(
        spacing: 12,
        runSpacing: 12,
        children: <Widget>[
          ElevatedButton.icon(
              onPressed: () => _selectSection(1),
              icon: const Icon(Icons.add_rounded),
              label: const Text('记录一次注射')),
          OutlinedButton.icon(
              onPressed: () => _selectSection(3),
              icon: const Icon(Icons.chat_bubble_outline_rounded),
              label: const Text('给医生留言')),
          OutlinedButton.icon(
              onPressed: () => _selectSection(4),
              icon: const Icon(Icons.image_outlined),
              label: const Text('查看影像批次')),
        ],
      );

  double? get _currentActivity {
    final profile = _profile;
    final latest = _latestInjection;
    if (profile == null) return null;
    final baseline = profile.baselineActivity ?? 0;
    if (latest?.postInjectionActivity == null ||
        profile.halfLife == null ||
        profile.halfLife! <= 0 ||
        latest?.injectionTime == null) {
      return profile.baselineActivity;
    }
    final hours =
        DateTime.now().difference(latest!.injectionTime!).inMinutes / 60;
    return calculateCurrentActivity(
      baseline: baseline,
      lastActivity: latest.postInjectionActivity!,
      hoursSinceLastInjection: hours,
      halfLife: profile.halfLife!,
    );
  }

  InjectionRecord? get _latestInjection =>
      _injections.isEmpty ? null : _injections.first;

  Color _riskColor(double? value) {
    switch (activityRiskFor(value)) {
      case ActivityRisk.critical:
      case ActivityRisk.high:
        return Colors.red.shade700;
      case ActivityRisk.moderate:
        return Colors.orange.shade800;
      case ActivityRisk.mild:
        return Colors.amber.shade800;
      case ActivityRisk.safe:
        return AppTheme.teal;
      case ActivityRisk.unknown:
        return Colors.blueGrey;
    }
  }

  String _number(double? value) =>
      value == null ? '—' : value.toStringAsFixed(value % 1 == 0 ? 0 : 1);

  String _shortDate(DateTime? date) =>
      date == null ? '—' : '${date.month}月${date.day}日';

  String _dateTime(DateTime? date) {
    if (date == null) return '时间未知';
    return '${date.year}-${_pad(date.month)}-${_pad(date.day)} ${_pad(date.hour)}:${_pad(date.minute)}';
  }

  String _pad(int value) => value.toString().padLeft(2, '0');

  Widget _activityPage() {
    final profile = _profile;
    final latest = _latestInjection;
    final predictions =
        profile?.halfLife == null || latest?.postInjectionActivity == null
            ? <double>[]
            : calculateHalfLifePredictions(
                baseline: profile!.baselineActivity ?? 0,
                lastActivity: latest!.postInjectionActivity!,
                halfLife: profile.halfLife!,
              );
    return _page(Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        SectionTitle(
          title: '活性与注射记录',
          subtitle: '按注射时间倒序排列；新增、编辑或删除后会重新从服务器读取。',
          action: PrimaryButton(
              label: '新增记录',
              icon: Icons.add_rounded,
              onPressed: _openInjectionEditor),
        ),
        const SizedBox(height: 18),
        MedicalCard(child: _activitySummary(profile, latest, predictions)),
        const SizedBox(height: 18),
        Row(
          children: <Widget>[
            Expanded(
                child: Text('全部记录（${_injections.length}）',
                    style: Theme.of(context)
                        .textTheme
                        .titleMedium
                        ?.copyWith(fontWeight: FontWeight.w800))),
            OutlinedButton.icon(
                onPressed: _openInjectionReport,
                icon: const Icon(Icons.print_outlined),
                label: const Text('导出 HTML 报告')),
          ],
        ),
        const SizedBox(height: 10),
        if (_sectionErrors['injections'] != null)
          ErrorView(
              message: _sectionErrors['injections']!, onRetry: _loadInjections)
        else if (_injections.isEmpty)
          const MedicalCard(
              child: EmptyState(
                  title: '还没有注射记录',
                  description: '完成一次治疗后，可以在这里记录因子、剂量和活性。',
                  icon: Icons.vaccines_outlined))
        else
          ..._injections.map(_injectionTile),
      ],
    ));
  }

  Widget _activitySummary(
      Patient? profile, InjectionRecord? latest, List<double> predictions) {
    final current = _currentActivity;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Expanded(
              child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: <Widget>[
                    const Text('当前活性估算',
                        style: TextStyle(color: Colors.black54)),
                    const SizedBox(height: 7),
                    Text(current == null ? '暂无数据' : '${_number(current)}%',
                        style: const TextStyle(
                            fontSize: 34,
                            fontWeight: FontWeight.w900,
                            color: AppTheme.ink)),
                    if (current != null) ...<Widget>[
                      const SizedBox(height: 6),
                      StatusChip(
                          label: activityRiskLabel(current),
                          color: _riskColor(current)),
                    ],
                  ]),
            ),
            Expanded(
              child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: <Widget>[
                    const Text('计算依据', style: TextStyle(color: Colors.black54)),
                    const SizedBox(height: 8),
                    Text(latest == null
                        ? '尚无最近一次注射'
                        : '最近注射：${_dateTime(latest.injectionTime)}'),
                    Text(profile?.halfLife == null
                        ? '未填写半衰期'
                        : '半衰期：${_number(profile!.halfLife)} 小时'),
                    Text('基础活性：${_number(profile?.baselineActivity ?? 0)}%'),
                  ]),
            ),
          ],
        ),
        const SizedBox(height: 20),
        Text('未来 1–6 个半衰期预测',
            style: Theme.of(context)
                .textTheme
                .titleSmall
                ?.copyWith(fontWeight: FontWeight.w800)),
        const SizedBox(height: 10),
        if (predictions.isEmpty)
          const Text('缺少半衰期或最近注射后的活性，暂时无法预测。',
              style: TextStyle(color: Colors.black54))
        else
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: <Widget>[
              for (var index = 0; index < predictions.length; index++)
                Container(
                  width: 105,
                  padding: const EdgeInsets.all(10),
                  decoration: BoxDecoration(
                      color: AppTheme.mint,
                      borderRadius: BorderRadius.circular(12)),
                  child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: <Widget>[
                        Text('第 ${index + 1} 个',
                            style: const TextStyle(
                                fontSize: 12, color: Colors.black54)),
                        const SizedBox(height: 5),
                        Text('${_number(predictions[index])}%',
                            style: const TextStyle(
                                fontWeight: FontWeight.w800,
                                color: AppTheme.teal)),
                      ]),
                ),
            ],
          ),
        const SizedBox(height: 12),
        const Text('预测仅用于趋势参考，不替代医生的用药方案或紧急就诊判断。',
            style: TextStyle(color: Colors.black54, fontSize: 12)),
      ],
    );
  }

  Widget _injectionTile(InjectionRecord record) => Padding(
        padding: const EdgeInsets.only(bottom: 10),
        child: MedicalCard(
          padding: const EdgeInsets.symmetric(horizontal: 18, vertical: 15),
          child: ExpansionTile(
            tilePadding: EdgeInsets.zero,
            childrenPadding: const EdgeInsets.only(bottom: 8),
            leading: CircleAvatar(
                backgroundColor: AppTheme.mint,
                foregroundColor: AppTheme.teal,
                child: const Icon(Icons.vaccines_outlined)),
            title: Text(
                '${_dateTime(record.injectionTime)} · ${record.factorType ?? '因子未知'}',
                style: const TextStyle(fontWeight: FontWeight.w800)),
            subtitle: Text(
                '${record.injectionSite ?? '治疗类型未记录'} · ${_number(record.injectionDosage)} IU'),
            trailing: PopupMenuButton<String>(
              tooltip: '记录操作',
              onSelected: (value) {
                if (value == 'edit') _openInjectionEditor(record: record);
                if (value == 'delete') _deleteInjection(record);
              },
              itemBuilder: (_) => const <PopupMenuEntry<String>>[
                PopupMenuItem(value: 'edit', child: Text('编辑')),
                PopupMenuItem(value: 'delete', child: Text('删除')),
              ],
            ),
            children: <Widget>[
              Align(
                alignment: Alignment.centerLeft,
                child: Wrap(
                  spacing: 18,
                  runSpacing: 8,
                  children: <Widget>[
                    _detail(
                        '注射后活性', '${_number(record.postInjectionActivity)}%'),
                    _detail('治疗类型', record.injectionSite ?? '未记录'),
                    _detail(
                        '出血部位',
                        record.bleedingSite == null
                            ? '无 / 未记录'
                            : '${record.bleedingSite}${record.bleedingSide ?? ''}'),
                    if (record.notes?.isNotEmpty == true)
                      _detail('备注', record.notes!),
                  ],
                ),
              ),
            ],
          ),
        ),
      );

  Widget _detail(String label, String value) => SizedBox(
      width: 180,
      child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Text(label,
                style: const TextStyle(color: Colors.black54, fontSize: 12)),
            const SizedBox(height: 3),
            Text(value, maxLines: 2, overflow: TextOverflow.ellipsis)
          ]));

  Future<void> _openInjectionEditor({InjectionRecord? record}) async {
    final draft = await showDialog<_InjectionDraft>(
      context: context,
      builder: (_) => _InjectionEditorDialog(record: record),
    );
    if (draft == null || !mounted) return;
    final api = AppController.of(context).api;
    final body = draft.toJson(_patientId);
    try {
      if (record == null) {
        await api.post('/api/add_injection_record.php', body: body);
      } else {
        await api.post('/api/update_injection_record.php',
            body: <String, dynamic>{'record_id': record.id, ...body});
      }
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text(record == null ? '注射记录已添加' : '注射记录已更新')));
      await _loadInjections();
    } on Object catch (error) {
      if (mounted) _showMessage(_readableError(error));
    }
  }

  Future<void> _deleteInjection(InjectionRecord record) async {
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (dialogContext) => AlertDialog(
        title: const Text('删除这条记录？'),
        content: const Text('删除会直接调用服务器接口，成功后将重新加载记录列表。此操作通常无法恢复。'),
        actions: <Widget>[
          TextButton(
              onPressed: () => Navigator.pop(dialogContext, false),
              child: const Text('取消')),
          FilledButton(
              onPressed: () => Navigator.pop(dialogContext, true),
              child: const Text('确认删除')),
        ],
      ),
    );
    if (confirmed != true || !mounted) return;
    try {
      await AppController.of(context)
          .api
          .post('/api/delete_injection_record.php', body: <String, dynamic>{
        'record_id': record.id,
        'patient_id': _patientId
      });
      if (!mounted) return;
      _showMessage('注射记录已删除');
      await _loadInjections();
    } on Object catch (error) {
      if (mounted) _showMessage(_readableError(error));
    }
  }

  Future<void> _openInjectionReport() async {
    final api = AppController.of(context).api;
    try {
      // Fetch through ApiClient so the request carries Bearer. Opening a
      // normal window cannot carry that header, therefore the resulting HTML
      // is opened from a blob URL and the token is never put in any URL.
      final htmlDocument = await api.getText('/api/export_pdf.php',
          query: <String, String>{'patient_id': '$_patientId'});
      final opened = await openPatientHtml(htmlDocument);
      if (!mounted) return;
      _showMessage(opened
          ? '已打开 HTML 报告，可在浏览器中打印或保存为 PDF。报告链接不含 token。'
          : '当前平台无法打开 HTML 报告，请在支持 Web 的浏览器中重试。');
    } on Object catch (error) {
      if (mounted) _showMessage('报告加载失败：${_readableError(error)}');
    }
  }

  Widget _profilePage() => _page(Form(
        key: _profileFormKey,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            SectionTitle(
                title: '个人资料',
                subtitle: '修改后会从 update_patient_info.php 的响应更新本页展示。'),
            const SizedBox(height: 18),
            if (_sectionErrors['profile'] != null)
              ErrorView(
                  message: _sectionErrors['profile']!, onRetry: _loadProfile)
            else ...<Widget>[
              MedicalCard(child: _profileForm()),
            ],
          ],
        ),
      ));

  Widget _profileForm() => Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          _responsiveFields(<Widget>[
            _field(_profileName, '姓名', required: true),
            _readonly(
                '登录手机号',
                _profile?.phone ??
                    '${AppController.of(context).session?.profile['phone'] ?? '—'}'),
          ]),
          const SizedBox(height: 14),
          _responsiveFields(<Widget>[
            DropdownButtonFormField<String>(
                initialValue: _profileGender,
                decoration: const InputDecoration(labelText: '性别'),
                items: const <DropdownMenuItem<String>>[
                  DropdownMenuItem(value: '男', child: Text('男')),
                  DropdownMenuItem(value: '女', child: Text('女'))
                ],
                onChanged: (value) =>
                    setState(() => _profileGender = value ?? '男')),
            _field(_profileAge, '年龄',
                keyboardType: TextInputType.number,
                validator: (value) => _boundedNumber(value, '年龄',
                    min: 0, max: 120, integer: true)),
          ]),
          const SizedBox(height: 14),
          _responsiveFields(<Widget>[
            _field(_profileProvince, '省份'),
            _field(_profileCity, '城市'),
          ]),
          const SizedBox(height: 14),
          _responsiveFields(<Widget>[
            _field(_profileWeight, '体重（kg）',
                keyboardType: TextInputType.number,
                validator: (value) =>
                    _boundedNumber(value, '体重', min: 0, max: 300)),
            _readonly('血友病类型', _profile?.hemophiliaType ?? '—'),
          ]),
          const SizedBox(height: 14),
          _responsiveFields(<Widget>[
            _field(_profileHalfLife, '半衰期（小时）',
                keyboardType: TextInputType.number,
                validator: (value) =>
                    _boundedNumber(value, '半衰期', min: 0, max: 999.99)),
            _field(_profileRecovery, '回收率',
                keyboardType: TextInputType.number,
                validator: (value) =>
                    _boundedNumber(value, '回收率', min: 0, max: 999.99)),
          ]),
          const SizedBox(height: 14),
          _responsiveFields(<Widget>[
            _field(_profileBaseline, '基础活性（%）',
                keyboardType: TextInputType.number,
                validator: (value) =>
                    _boundedNumber(value, '基础活性', min: 0, max: 100)),
            SwitchListTile(
                contentPadding: EdgeInsets.zero,
                title: const Text('存在抑制物'),
                value: _profileInhibitor,
                onChanged: (value) =>
                    setState(() => _profileInhibitor = value)),
          ]),
          const SizedBox(height: 10),
          Align(
              alignment: Alignment.centerRight,
              child: PrimaryButton(
                  label: '保存资料',
                  icon: Icons.save_outlined,
                  busy: _profileSaving,
                  onPressed: _saveProfile)),
        ],
      );

  Widget _responsiveFields(List<Widget> fields) => LayoutBuilder(
      builder: (context, constraints) => constraints.maxWidth < 600
          ? Column(
              children: fields
                  .map((field) => Padding(
                      padding: const EdgeInsets.only(bottom: 14), child: field))
                  .toList())
          : Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: fields
                  .map((field) => Expanded(
                      child: Padding(
                          padding: const EdgeInsets.only(right: 12),
                          child: field)))
                  .toList()));

  Widget _field(TextEditingController controller, String label,
          {bool required = false,
          TextInputType? keyboardType,
          String? Function(String?)? validator}) =>
      TextFormField(
          controller: controller,
          keyboardType: keyboardType,
          decoration: InputDecoration(labelText: required ? '$label *' : label),
          validator: required
              ? (value) => value == null || value.trim().isEmpty
                  ? '请输入$label'
                  : validator?.call(value)
              : validator);

  Widget _readonly(String label, String value) => TextFormField(
      initialValue: value,
      readOnly: true,
      decoration: InputDecoration(labelText: label, filled: true));

  String? _boundedNumber(String? value, String label,
      {required double min, required double max, bool integer = false}) {
    if (value == null || value.trim().isEmpty) return null;
    final parsed = integer
        ? int.tryParse(value.trim())?.toDouble()
        : double.tryParse(value.trim());
    if (parsed == null || !parsed.isFinite) return '$label请输入数字';
    if (parsed < min || parsed > max) return '$label应在 $min–$max 范围内';
    return null;
  }

  Future<void> _saveProfile() async {
    if (!(_profileFormKey.currentState?.validate() ?? false)) return;
    setState(() => _profileSaving = true);
    final values = <String, dynamic>{
      'patient_id': _patientId,
      'name': _profileName.text.trim(),
      'gender': _profileGender,
      'age': int.tryParse(_profileAge.text.trim()),
      'province': _profileProvince.text.trim(),
      'city': _profileCity.text.trim(),
      'weight': double.tryParse(_profileWeight.text.trim()),
      'half_life': double.tryParse(_profileHalfLife.text.trim()),
      'recovery_rate': double.tryParse(_profileRecovery.text.trim()),
      'baseline_activity': double.tryParse(_profileBaseline.text.trim()),
      'inhibitor': _profileInhibitor ? 1 : 0,
    };
    // Empty optional numeric fields should be sent as null so a cleared
    // value can be represented by the existing API.
    try {
      final response = await AppController.of(context)
          .api
          .post('/api/update_patient_info.php', body: values);
      final updated = Patient.fromJson(_asMap(response.data));
      if (!mounted) return;
      setState(() {
        _profile = updated;
        _syncProfileForm(updated);
        _sectionErrors.remove('profile');
      });
      _showMessage('个人资料已更新');
    } on Object catch (error) {
      if (mounted) _showMessage(_readableError(error));
    } finally {
      if (mounted) setState(() => _profileSaving = false);
    }
  }

  Widget _messagesPage() => _page(Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          SectionTitle(
            title: '医患留言',
            subtitle: '提交后状态为待回复；待回复留言可以撤回。',
            action: PrimaryButton(
                label: '新建留言',
                icon: Icons.add_comment_outlined,
                onPressed: _openMessageEditor),
          ),
          const SizedBox(height: 18),
          if (_sectionErrors['messages'] != null)
            ErrorView(
                message: _sectionErrors['messages']!, onRetry: _loadMessages)
          else if (_messages.isEmpty)
            const MedicalCard(
                child: EmptyState(
                    title: '暂无留言',
                    description: '有疑问时，可以向医疗团队提交一条清晰的咨询。',
                    icon: Icons.forum_outlined))
          else
            ..._messages.map(_messageTile),
        ],
      ));

  Widget _messageTile(MedicalMessage message) {
    final pending = message.status.toLowerCase() == 'pending';
    final status =
        pending ? '待回复' : (message.status.isEmpty ? '状态未知' : message.status);
    final statusColor = pending ? AppTheme.coral : AppTheme.teal;
    final reply = message.reply;
    return Padding(
      padding: const EdgeInsets.only(bottom: 12),
      child: MedicalCard(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Row(children: <Widget>[
              Expanded(
                  child: Text(_dateTime(message.createdAt),
                      style: const TextStyle(color: Colors.black54))),
              StatusChip(label: status, color: statusColor)
            ]),
            const SizedBox(height: 12),
            Text(message.content.isEmpty ? '（接口未返回留言正文）' : message.content,
                style: const TextStyle(fontSize: 16, height: 1.45)),
            if (message.department.isNotEmpty ||
                message.medicalInsuranceType.isNotEmpty) ...<Widget>[
              const SizedBox(height: 10),
              Text(
                  '咨询科室：${message.department.isEmpty ? '未填写' : message.department} · 医保：${message.medicalInsuranceType.isEmpty ? '未填写' : message.medicalInsuranceType}',
                  style: const TextStyle(color: Colors.black54, fontSize: 12)),
            ],
            const Divider(height: 24),
            if (reply == null)
              Text(pending ? '医生回复后会在这里显示。' : '接口暂未返回回复正文。',
                  style: const TextStyle(color: Colors.black54))
            else ...<Widget>[
              Row(children: <Widget>[
                const Icon(Icons.reply_rounded, size: 18, color: AppTheme.teal),
                const SizedBox(width: 7),
                Text(
                    '医生回复${reply.doctorName.isEmpty ? '' : ' · ${reply.doctorName}'}',
                    style: const TextStyle(
                        fontWeight: FontWeight.w700, color: AppTheme.teal))
              ]),
              const SizedBox(height: 7),
              Text(reply.content.isEmpty ? '接口暂未返回回复正文。' : reply.content,
                  style: const TextStyle(height: 1.45)),
            ],
            if (pending) ...<Widget>[
              const SizedBox(height: 12),
              Align(
                  alignment: Alignment.centerRight,
                  child: TextButton.icon(
                      onPressed: () => _retractMessage(message),
                      icon: const Icon(Icons.undo_rounded),
                      label: const Text('撤回留言'))),
            ],
          ],
        ),
      ),
    );
  }

  Future<void> _openMessageEditor() async {
    final profile = _profile ?? AppController.of(context).patient;
    final draft = await showDialog<_MessageDraft>(
        context: context,
        builder: (_) => _MessageEditorDialog(profile: profile));
    if (draft == null || !mounted) return;
    try {
      await AppController.of(context)
          .api
          .post('/api/submit_message.php', body: <String, dynamic>{
        'patient_id': _patientId,
        ...draft.toJson(),
      });
      if (!mounted) return;
      _showMessage('留言已提交，医生会尽快回复');
      await _loadMessages();
    } on Object catch (error) {
      if (mounted) _showMessage(_readableError(error));
    }
  }

  Future<void> _retractMessage(MedicalMessage message) async {
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (dialogContext) => AlertDialog(
        title: const Text('撤回这条留言？'),
        content: const Text('只有待回复状态的留言可以撤回。'),
        actions: <Widget>[
          TextButton(
              onPressed: () => Navigator.pop(dialogContext, false),
              child: const Text('取消')),
          FilledButton(
              onPressed: () => Navigator.pop(dialogContext, true),
              child: const Text('确认撤回')),
        ],
      ),
    );
    if (confirmed != true || !mounted) return;
    try {
      await AppController.of(context).api.post('/api/retract_message.php',
          body: <String, dynamic>{
            'message_id': message.id,
            'patient_id': _patientId
          });
      if (!mounted) return;
      _showMessage('留言已撤回');
      await _loadMessages();
    } on Object catch (error) {
      if (mounted) _showMessage(_readableError(error));
    }
  }

  Widget _dicomPage() => _page(Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          SectionTitle(
              title: '影像批次',
              subtitle: '按批次查看上传的 DICOM 文件，分页加载。',
              action: PrimaryButton(
                  label: '上传影像',
                  icon: Icons.upload_file_rounded,
                  onPressed: _openDicomUploader)),
          const SizedBox(height: 12),
          Row(children: <Widget>[
            Expanded(
                child: Text('共 $_dicomTotal 个批次',
                    style: const TextStyle(color: Colors.black54))),
            OutlinedButton.icon(
                onPressed: () => unawaited(openLegacyPatientViewer()),
                icon: const Icon(Icons.open_in_new_rounded),
                label: const Text('旧版影像浏览器（本地文件）'))
          ]),
          const SizedBox(height: 14),
          if (_sectionErrors['dicom'] != null)
            ErrorView(
                message: _sectionErrors['dicom']!,
                onRetry: () => _loadDicom(page: _dicomPageNumber))
          else if (_batches.isEmpty)
            const MedicalCard(
                child: EmptyState(
                    title: '暂无影像批次',
                    description: '可上传 DICOM 或 ZIP 文件（.dcm、.dicom、.zip）。',
                    icon: Icons.image_search_outlined))
          else
            ..._batches.map(_batchTile),
          if (_dicomTotalPages > 1) _dicomPager(),
          const SizedBox(height: 12),
          const Text(
              '旧版通用入口只用于浏览本地文件。批次查看会携带编码后的 patient_id 和 batch_id，绝不携带 token。删除批次语义：服务端当前接口会删除数据库记录及存储目录，不是可恢复的软删除。',
              style: TextStyle(color: Colors.black54, fontSize: 12)),
        ],
      ));

  Widget _batchTile(DicomBatch batch) => Padding(
        padding: const EdgeInsets.only(bottom: 12),
        child: MedicalCard(
          child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                Row(children: <Widget>[
                  const Icon(Icons.folder_copy_outlined, color: AppTheme.teal),
                  const SizedBox(width: 10),
                  Expanded(
                      child: Text(
                          batch.folderName.isEmpty
                              ? '影像批次 ${batch.id}'
                              : batch.folderName,
                          style: const TextStyle(
                              fontWeight: FontWeight.w800, fontSize: 16))),
                  IconButton(
                      tooltip: '删除批次',
                      onPressed: () => _deleteDicomBatch(batch),
                      icon: const Icon(Icons.delete_outline_rounded,
                          color: Colors.redAccent)),
                ]),
                Align(
                    alignment: Alignment.centerRight,
                    child: OutlinedButton.icon(
                        onPressed: () => unawaited(openLegacyPatientViewer(
                            patientId: _patientId, batchId: batch.id)),
                        icon: const Icon(Icons.open_in_new_rounded),
                        label: const Text('在旧版查看此批次'))),
                const SizedBox(height: 7),
                Wrap(spacing: 16, runSpacing: 8, children: <Widget>[
                  _detail('批次 ID', batch.id),
                  _detail('文件数', '${batch.fileCount} 个'),
                  _detail(
                      '总大小',
                      batch.totalSizeFormatted.isEmpty
                          ? '${batch.totalSize} B'
                          : batch.totalSizeFormatted),
                  _detail('上传时间', _dateTime(batch.uploadTime)),
                  if ((batch.modality).isNotEmpty)
                    _detail('模态', batch.modality),
                ]),
                if (batch.studyDescription?.isNotEmpty == true ||
                    batch.institutionName?.isNotEmpty == true) ...<Widget>[
                  const SizedBox(height: 12),
                  Text(
                      '${batch.studyDescription ?? '未填写检查描述'}${batch.institutionName == null ? '' : ' · ${batch.institutionName}'}',
                      style: const TextStyle(color: Colors.black54)),
                ],
                if (batch.files.isNotEmpty) ...<Widget>[
                  const SizedBox(height: 12),
                  Text(
                      '预览文件：${batch.files.map((file) => file.fileName).join('、')}',
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                      style:
                          const TextStyle(fontSize: 12, color: Colors.black54)),
                ],
              ]),
        ),
      );

  Widget _dicomPager() =>
      Row(mainAxisAlignment: MainAxisAlignment.center, children: <Widget>[
        IconButton(
            onPressed: _dicomPageNumber > 1
                ? () => _loadDicom(page: _dicomPageNumber - 1)
                : null,
            icon: const Icon(Icons.chevron_left_rounded)),
        Text('第 $_dicomPageNumber / $_dicomTotalPages 页'),
        IconButton(
            onPressed: _dicomPageNumber < _dicomTotalPages
                ? () => _loadDicom(page: _dicomPageNumber + 1)
                : null,
            icon: const Icon(Icons.chevron_right_rounded)),
      ]);

  Future<void> _openDicomUploader() async {
    final draft = await showDialog<_DicomDraft>(
        context: context, builder: (_) => const _DicomUploaderDialog());
    if (draft == null || !mounted) return;
    try {
      final files = await pickPatientFiles();
      if (files.isEmpty || !mounted) return;
      _showMessage('正在上传 ${files.length} 个文件…');
      await AppController.of(context).api.uploadMultipart(
            '/api/upload_dicom.php',
            fields: <String, String>{
              'patient_id': '$_patientId',
              if (draft.folderName.isNotEmpty) 'folder_name': draft.folderName,
              if (draft.notes.isNotEmpty) 'notes': draft.notes
            },
            files: files
                .map((file) => ApiFile(
                    field: 'files[]', filename: file.name, bytes: file.bytes))
                .toList(),
          );
      if (!mounted) return;
      _showMessage('影像上传成功');
      await _loadDicom(page: 1);
    } on Object catch (error) {
      if (mounted) _showMessage(_readableError(error));
    }
  }

  Future<void> _deleteDicomBatch(DicomBatch batch) async {
    final confirmed = await showDialog<bool>(
        context: context,
        builder: (dialogContext) => AlertDialog(
              title: const Text('删除影像批次？'),
              content: const Text('服务端当前会删除该批次的数据库记录及存储目录，不是软删除，成功后通常无法恢复。'),
              actions: <Widget>[
                TextButton(
                    onPressed: () => Navigator.pop(dialogContext, false),
                    child: const Text('取消')),
                FilledButton(
                    onPressed: () => Navigator.pop(dialogContext, true),
                    child: const Text('确认删除')),
              ],
            ));
    if (confirmed != true || !mounted) return;
    try {
      await AppController.of(context).api.post('/api/delete_dicom.php',
          body: <String, dynamic>{
            'patient_id': _patientId,
            'dicom_batch_id': batch.id
          });
      if (!mounted) return;
      _showMessage('影像批次已删除');
      await _loadDicom(page: _dicomPageNumber);
    } on Object catch (error) {
      if (mounted) _showMessage(_readableError(error));
    }
  }

  Widget _assistantPage() {
    if (_aiLoading && !_aiLoaded)
      return const LoadingView(label: '正在加载 AI 患者数据…');
    return _page(
        Column(crossAxisAlignment: CrossAxisAlignment.start, children: <Widget>[
      SectionTitle(title: 'AI 健康助手', subtitle: '回答仅作健康信息参考，不能替代医生诊断或急救。'),
      const SizedBox(height: 16),
      if (_aiError != null)
        ErrorView(
            message: _aiError!,
            onRetry: () {
              setState(() {
                _aiLoaded = false;
              });
              _loadAi();
            })
      else ...<Widget>[
        if (_aiData != null)
          MedicalCard(
              color: AppTheme.mint,
              child: Wrap(spacing: 18, runSpacing: 8, children: <Widget>[
                Text('当前活性：${_aiData!['current_activity'] ?? '—'}%',
                    style: const TextStyle(fontWeight: FontWeight.w700)),
                Text('半衰期：${_aiData!['half_life'] ?? '—'} 小时',
                    style: const TextStyle(fontWeight: FontWeight.w700)),
                Text('血友病类型：${_aiData!['hemophilia_type'] ?? '—'}',
                    style: const TextStyle(fontWeight: FontWeight.w700)),
              ])),
        const SizedBox(height: 14),
        Wrap(spacing: 8, runSpacing: 8, children: <Widget>[
          for (final prompt in const <String>[
            '我现在的活性意味着什么？',
            '如何记录一次注射？',
            '什么时候需要联系医生？'
          ])
            ActionChip(
                label: Text(prompt),
                onPressed: _aiSending ? null : () => _sendAi(prompt)),
        ]),
        const SizedBox(height: 14),
        if (_conversation.isNotEmpty) ...<Widget>[
          for (final item in _conversation)
            _chatBubble(item['role'] == 'user', item['content'] ?? ''),
          const SizedBox(height: 8),
        ],
        MedicalCard(
            child: Row(
                crossAxisAlignment: CrossAxisAlignment.end,
                children: <Widget>[
              Expanded(
                  child: TextField(
                      controller: _aiComposer,
                      minLines: 1,
                      maxLines: 4,
                      enabled: !_aiSending,
                      decoration: const InputDecoration(
                          labelText: '输入你的问题', hintText: '例如：最近一次注射后如何观察？'),
                      onSubmitted: _sendAi)),
              const SizedBox(width: 10),
              IconButton.filled(
                  tooltip: '发送',
                  onPressed:
                      _aiSending ? null : () => _sendAi(_aiComposer.text),
                  icon: _aiSending
                      ? const SizedBox(
                          width: 20,
                          height: 20,
                          child: CircularProgressIndicator(strokeWidth: 2))
                      : const Icon(Icons.send_rounded)),
            ])),
      ],
    ]));
  }

  Widget _chatBubble(bool user, String content) => Align(
        alignment: user ? Alignment.centerRight : Alignment.centerLeft,
        child: Container(
          constraints: const BoxConstraints(maxWidth: 720),
          margin: const EdgeInsets.only(bottom: 9),
          padding: const EdgeInsets.symmetric(horizontal: 15, vertical: 11),
          decoration: BoxDecoration(
              color: user ? AppTheme.teal : Colors.white,
              borderRadius: BorderRadius.circular(16)),
          child: Text(content,
              style: TextStyle(
                  color: user ? Colors.white : AppTheme.ink, height: 1.45)),
        ),
      );

  Future<void> _sendAi(String value) async {
    final message = value.trim();
    if (message.isEmpty || _aiSending) return;
    _aiComposer.clear();
    final assistantIndex = _conversation.length + 1;
    setState(() {
      _conversation.add(<String, String>{'role': 'user', 'content': message});
      _conversation.add(<String, String>{'role': 'assistant', 'content': ''});
      _aiSending = true;
    });
    try {
      final stream = AppController.of(context)
          .api
          .stream('/api/send_ai_message_stream.php', body: <String, dynamic>{
        'patient_id': _patientId,
        'message': message,
        'conversation_history': _conversation.take(assistantIndex).toList(),
        'patient_data': _aiData,
      });
      await for (final payload in stream) {
        final event = _asMap(jsonDecode(payload));
        final type = '${event['type'] ?? ''}';
        if (type == 'token') {
          if (mounted)
            setState(() => _conversation[assistantIndex]['content'] =
                '${_conversation[assistantIndex]['content']}${event['content'] ?? ''}');
        } else if (type == 'error') {
          throw ApiException('${event['message'] ?? 'AI 服务暂时不可用'}');
        } else if (type == 'done') {
          break;
        }
      }
    } on Object catch (error) {
      if (mounted) {
        setState(() => _conversation[assistantIndex]['content'] =
            '发送失败：${_readableError(error)}');
      }
    } finally {
      if (mounted) setState(() => _aiSending = false);
    }
  }

  void _showMessage(String message) => ScaffoldMessenger.of(context)
      .showSnackBar(SnackBar(content: Text(message)));
}

class _PatientSection {
  const _PatientSection(this.label, this.icon);
  final String label;
  final IconData icon;
}

class _InjectionDraft {
  const _InjectionDraft(
      {required this.time,
      required this.dosage,
      required this.factor,
      required this.treatment,
      this.bleedingSite = '',
      this.bleedingSide = '',
      this.notes = ''});
  final DateTime time;
  final double dosage;
  final String factor;
  final String treatment;
  final String bleedingSite;
  final String bleedingSide;
  final String notes;
  Map<String, dynamic> toJson(int patientId) => <String, dynamic>{
        'patient_id': patientId,
        'injection_time':
            '${time.year}-${time.month.toString().padLeft(2, '0')}-${time.day.toString().padLeft(2, '0')} ${time.hour.toString().padLeft(2, '0')}:${time.minute.toString().padLeft(2, '0')}:00',
        'injection_dosage': dosage,
        'factor_type': factor,
        'injection_site': treatment,
        'bleeding_site': bleedingSite.isEmpty ? null : bleedingSite,
        'bleeding_side': bleedingSide.isEmpty ? null : bleedingSide,
        'notes': notes.isEmpty ? null : notes
      };
}

class _MessageDraft {
  const _MessageDraft(
      {required this.name,
      required this.phone,
      required this.age,
      required this.province,
      required this.city,
      required this.antibody,
      required this.department,
      required this.insurance,
      required this.content});
  final String name,
      phone,
      province,
      city,
      antibody,
      department,
      insurance,
      content;
  final int age;
  Map<String, dynamic> toJson() => <String, dynamic>{
        'patient_name': name,
        'phone': phone,
        'age': age,
        'province': province,
        'city': city,
        'antibody': antibody,
        'department': department,
        'medical_insurance_type': insurance,
        'content': content
      };
}

class _DicomDraft {
  const _DicomDraft({this.folderName = '', this.notes = ''});
  final String folderName, notes;
}

class _InjectionEditorDialog extends StatefulWidget {
  const _InjectionEditorDialog({this.record});
  final InjectionRecord? record;
  @override
  State<_InjectionEditorDialog> createState() => _InjectionEditorDialogState();
}

class _InjectionEditorDialogState extends State<_InjectionEditorDialog> {
  final _formKey = GlobalKey<FormState>();
  late final TextEditingController _date;
  late final TextEditingController _time;
  late final TextEditingController _dose;
  late final TextEditingController _notes;
  late String _factor;
  late String _treatment;
  String _bleedingSite = '';
  String _bleedingSide = '';

  static const _factors = <String>['VIII', 'IX', 'VWF'];
  static const _treatments = <String>['规律性替代治疗', '出血后治疗', '手术前预防'];
  static const _bleedingSites = <String>[
    '肩',
    '肘',
    '腕',
    '髋',
    '膝',
    '踝',
    '髂腰肌',
    '其他肌肉'
  ];

  @override
  void initState() {
    super.initState();
    final source = widget.record?.injectionTime?.toLocal() ?? DateTime.now();
    _date = TextEditingController(
        text: '${source.year}-${_pad(source.month)}-${_pad(source.day)}');
    _time = TextEditingController(
        text: '${_pad(source.hour)}:${_pad(source.minute)}');
    _dose = TextEditingController(
        text: widget.record?.injectionDosage?.toString() ?? '');
    _notes = TextEditingController(text: widget.record?.notes ?? '');
    _factor = _factors.contains(widget.record?.factorType)
        ? widget.record!.factorType!
        : 'VIII';
    _treatment = _treatments.contains(widget.record?.injectionSite)
        ? widget.record!.injectionSite!
        : _treatments.first;
    _bleedingSite = _bleedingSites.contains(widget.record?.bleedingSite)
        ? widget.record!.bleedingSite!
        : '';
    _bleedingSide =
        widget.record?.bleedingSide == '左' || widget.record?.bleedingSide == '右'
            ? widget.record!.bleedingSide!
            : '';
  }

  static String _pad(int value) => value.toString().padLeft(2, '0');

  @override
  void dispose() {
    for (final controller in <TextEditingController>[
      _date,
      _time,
      _dose,
      _notes
    ]) controller.dispose();
    super.dispose();
  }

  DateTime? _dateTime() =>
      DateTime.tryParse('${_date.text.trim()} ${_time.text.trim()}');

  Future<void> _chooseDate() async {
    final initial = _dateTime() ?? DateTime.now();
    final date = await showDatePicker(
        context: context,
        initialDate: initial,
        firstDate: DateTime(1900),
        lastDate: DateTime.now().add(const Duration(days: 365)));
    if (date != null)
      setState(() =>
          _date.text = '${date.year}-${_pad(date.month)}-${_pad(date.day)}');
  }

  Future<void> _chooseTime() async {
    final source = _dateTime() ?? DateTime.now();
    final time = await showTimePicker(
        context: context, initialTime: TimeOfDay.fromDateTime(source));
    if (time != null)
      setState(() => _time.text = '${_pad(time.hour)}:${_pad(time.minute)}');
  }

  String? _number(String? value, String label,
      {required double min, required double max}) {
    final parsed = double.tryParse(value?.trim() ?? '');
    if (parsed == null || !parsed.isFinite) return '请输入$label';
    if (parsed < min || parsed > max) return '$label应在 $min–$max 范围内';
    return null;
  }

  @override
  Widget build(BuildContext context) => AlertDialog(
        title: Text(widget.record == null ? '新增注射记录' : '编辑注射记录'),
        content: SizedBox(
            width: 560,
            child: SingleChildScrollView(
                child: Form(
                    key: _formKey,
                    child: Column(
                        mainAxisSize: MainAxisSize.min,
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: <Widget>[
                          Row(children: <Widget>[
                            Expanded(
                                child: TextFormField(
                                    controller: _date,
                                    readOnly: true,
                                    onTap: _chooseDate,
                                    decoration: const InputDecoration(
                                        labelText: '注射日期 *',
                                        suffixIcon: Icon(
                                            Icons.calendar_today_outlined)),
                                    validator: (value) => _dateTime() == null
                                        ? '请输入 YYYY-MM-DD 日期'
                                        : null)),
                            const SizedBox(width: 10),
                            Expanded(
                                child: TextFormField(
                                    controller: _time,
                                    readOnly: true,
                                    onTap: _chooseTime,
                                    decoration: const InputDecoration(
                                        labelText: '注射时间 *',
                                        suffixIcon:
                                            Icon(Icons.schedule_rounded)),
                                    validator: (value) => _dateTime() == null
                                        ? '请输入 HH:MM 时间'
                                        : null))
                          ]),
                          const SizedBox(height: 12),
                          Row(children: <Widget>[
                            Expanded(
                                child: DropdownButtonFormField<String>(
                                    initialValue: _factor,
                                    decoration: const InputDecoration(
                                        labelText: '因子类型 *'),
                                    items: _factors
                                        .map((value) => DropdownMenuItem(
                                            value: value, child: Text(value)))
                                        .toList(),
                                    onChanged: (value) =>
                                        setState(() => _factor = value!))),
                            const SizedBox(width: 10),
                            Expanded(
                                child: TextFormField(
                                    controller: _dose,
                                    keyboardType: TextInputType.number,
                                    decoration: const InputDecoration(
                                        labelText: '剂量（IU） *'),
                                    validator: (value) => _number(value, '剂量',
                                        min: 0.01, max: 1000000)))
                          ]),
                          const SizedBox(height: 12),
                          DropdownButtonFormField<String>(
                              initialValue: _treatment,
                              decoration:
                                  const InputDecoration(labelText: '治疗类型 *'),
                              items: _treatments
                                  .map((value) => DropdownMenuItem(
                                      value: value, child: Text(value)))
                                  .toList(),
                              onChanged: (value) =>
                                  setState(() => _treatment = value!)),
                          const SizedBox(height: 12),
                          const Padding(
                              padding: EdgeInsets.only(top: 2),
                              child: Text('注射后活性由服务端按资料和既往记录计算，保存后会刷新记录。',
                                  style: TextStyle(color: Colors.black54))),
                          if (_treatment == '出血后治疗') ...<Widget>[
                            const SizedBox(height: 12),
                            Row(children: <Widget>[
                              Expanded(
                                  child: DropdownButtonFormField<String>(
                                      initialValue: _bleedingSite.isEmpty
                                          ? null
                                          : _bleedingSite,
                                      decoration: const InputDecoration(
                                          labelText: '出血部位 *'),
                                      items: _bleedingSites
                                          .map((value) => DropdownMenuItem(
                                              value: value, child: Text(value)))
                                          .toList(),
                                      validator: (value) =>
                                          value == null ? '请选择出血部位' : null,
                                      onChanged: (value) => setState(
                                          () => _bleedingSite = value ?? ''))),
                              const SizedBox(width: 10),
                              Expanded(
                                  child: DropdownButtonFormField<String>(
                                      initialValue: _bleedingSide.isEmpty
                                          ? null
                                          : _bleedingSide,
                                      decoration: const InputDecoration(
                                          labelText: '出血侧 *'),
                                      items: const <DropdownMenuItem<String>>[
                                        DropdownMenuItem(
                                            value: '左', child: Text('左')),
                                        DropdownMenuItem(
                                            value: '右', child: Text('右'))
                                      ],
                                      validator: (value) =>
                                          value == null ? '请选择出血侧' : null,
                                      onChanged: (value) => setState(
                                          () => _bleedingSide = value ?? '')))
                            ]),
                          ],
                          const SizedBox(height: 12),
                          TextFormField(
                              controller: _notes,
                              maxLines: 3,
                              decoration:
                                  const InputDecoration(labelText: '备注（可选）')),
                        ])))),
        actions: <Widget>[
          TextButton(
              onPressed: () => Navigator.pop(context), child: const Text('取消')),
          FilledButton(onPressed: _save, child: const Text('保存')),
        ],
      );

  void _save() {
    if (!(_formKey.currentState?.validate() ?? false)) return;
    final date = _dateTime();
    if (date == null) return;
    Navigator.pop(
        context,
        _InjectionDraft(
            time: date,
            dosage: double.parse(_dose.text.trim()),
            factor: _factor,
            treatment: _treatment,
            bleedingSite: _bleedingSite,
            bleedingSide: _bleedingSide,
            notes: _notes.text.trim()));
  }
}

class _MessageEditorDialog extends StatefulWidget {
  const _MessageEditorDialog({required this.profile});
  final Patient? profile;
  @override
  State<_MessageEditorDialog> createState() => _MessageEditorDialogState();
}

class _MessageEditorDialogState extends State<_MessageEditorDialog> {
  final _formKey = GlobalKey<FormState>();
  late final TextEditingController _name;
  late final TextEditingController _phone;
  late final TextEditingController _age;
  late final TextEditingController _province;
  late final TextEditingController _city;
  late final TextEditingController _insurance;
  late final TextEditingController _content;
  String _antibody = 'no';
  String _department = '血液内科';
  static const _departments = <String>[
    '血液内科',
    '关节与运动医学科',
    '康复科',
    '普通外科',
    '牙科',
    '心理与精神科',
    '神经内科或外科'
  ];

  @override
  void initState() {
    super.initState();
    final profile = widget.profile;
    _name = TextEditingController(text: profile?.name ?? '');
    _phone = TextEditingController(text: profile?.phone ?? '');
    _age = TextEditingController(text: profile?.age?.toString() ?? '18');
    _province = TextEditingController(text: profile?.province ?? '');
    _city = TextEditingController(text: profile?.city ?? '');
    _insurance = TextEditingController(text: '');
    _content = TextEditingController();
  }

  @override
  void dispose() {
    for (final controller in <TextEditingController>[
      _name,
      _phone,
      _age,
      _province,
      _city,
      _insurance,
      _content
    ]) controller.dispose();
    super.dispose();
  }

  String? _required(String? value, String label) =>
      value == null || value.trim().isEmpty ? '请输入$label' : null;

  @override
  Widget build(BuildContext context) => AlertDialog(
        title: const Text('新建留言'),
        content: SizedBox(
            width: 600,
            child: SingleChildScrollView(
                child: Form(
                    key: _formKey,
                    child: Column(
                        mainAxisSize: MainAxisSize.min,
                        children: <Widget>[
                          Row(children: <Widget>[
                            Expanded(
                                child: TextFormField(
                                    controller: _name,
                                    decoration: const InputDecoration(
                                        labelText: '姓名 *'),
                                    validator: (value) =>
                                        _required(value, '姓名'))),
                            const SizedBox(width: 10),
                            Expanded(
                                child: TextFormField(
                                    controller: _phone,
                                    keyboardType: TextInputType.phone,
                                    decoration: const InputDecoration(
                                        labelText: '联系电话 *'),
                                    validator: (value) =>
                                        !RegExp(r'^1[3-9]\d{9}$')
                                                .hasMatch(value?.trim() ?? '')
                                            ? '请输入有效手机号'
                                            : null))
                          ]),
                          const SizedBox(height: 12),
                          Row(children: <Widget>[
                            Expanded(
                                child: TextFormField(
                                    controller: _age,
                                    keyboardType: TextInputType.number,
                                    decoration: const InputDecoration(
                                        labelText: '年龄 *'),
                                    validator: (value) {
                                      final age =
                                          int.tryParse(value?.trim() ?? '');
                                      return age == null || age < 1 || age > 120
                                          ? '年龄应为 1–120'
                                          : null;
                                    })),
                            const SizedBox(width: 10),
                            Expanded(
                                child: TextFormField(
                                    controller: _province,
                                    decoration: const InputDecoration(
                                        labelText: '省份 *'),
                                    validator: (value) =>
                                        _required(value, '省份'))),
                            const SizedBox(width: 10),
                            Expanded(
                                child: TextFormField(
                                    controller: _city,
                                    decoration: const InputDecoration(
                                        labelText: '城市 *'),
                                    validator: (value) =>
                                        _required(value, '城市')))
                          ]),
                          const SizedBox(height: 12),
                          Row(children: <Widget>[
                            Expanded(
                                child: DropdownButtonFormField<String>(
                                    initialValue: _antibody,
                                    decoration: const InputDecoration(
                                        labelText: '抗体情况 *'),
                                    items: const <DropdownMenuItem<String>>[
                                      DropdownMenuItem(
                                          value: 'no', child: Text('无')),
                                      DropdownMenuItem(
                                          value: 'yes', child: Text('有'))
                                    ],
                                    onChanged: (value) =>
                                        setState(() => _antibody = value!))),
                            const SizedBox(width: 10),
                            Expanded(
                                child: DropdownButtonFormField<String>(
                                    initialValue: _department,
                                    decoration: const InputDecoration(
                                        labelText: '咨询科室 *'),
                                    items: _departments
                                        .map((value) => DropdownMenuItem(
                                            value: value, child: Text(value)))
                                        .toList(),
                                    onChanged: (value) =>
                                        setState(() => _department = value!)))
                          ]),
                          const SizedBox(height: 12),
                          TextFormField(
                              controller: _insurance,
                              decoration:
                                  const InputDecoration(labelText: '医保类型 *'),
                              validator: (value) => _required(value, '医保类型')),
                          const SizedBox(height: 12),
                          TextFormField(
                              controller: _content,
                              maxLines: 5,
                              decoration: const InputDecoration(
                                  labelText: '留言内容 *',
                                  hintText: '请描述症状、用药疑问或希望咨询的事项'),
                              validator: (value) => _required(value, '留言内容')),
                        ])))),
        actions: <Widget>[
          TextButton(
              onPressed: () => Navigator.pop(context), child: const Text('取消')),
          FilledButton(onPressed: _save, child: const Text('提交留言')),
        ],
      );

  void _save() {
    if (!(_formKey.currentState?.validate() ?? false)) return;
    Navigator.pop(
        context,
        _MessageDraft(
            name: _name.text.trim(),
            phone: _phone.text.trim(),
            age: int.parse(_age.text.trim()),
            province: _province.text.trim(),
            city: _city.text.trim(),
            antibody: _antibody,
            department: _department,
            insurance: _insurance.text.trim(),
            content: _content.text.trim()));
  }
}

class _DicomUploaderDialog extends StatefulWidget {
  const _DicomUploaderDialog();
  @override
  State<_DicomUploaderDialog> createState() => _DicomUploaderDialogState();
}

class _DicomUploaderDialogState extends State<_DicomUploaderDialog> {
  final _folder = TextEditingController();
  final _notes = TextEditingController();
  @override
  void dispose() {
    _folder.dispose();
    _notes.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => AlertDialog(
        title: const Text('上传影像'),
        content: SizedBox(
            width: 450,
            child: Column(mainAxisSize: MainAxisSize.min, children: <Widget>[
              const Align(
                  alignment: Alignment.centerLeft,
                  child: Text(
                      '下一步会打开文件选择器，上传字段为 files[]。仅选择 DICOM 或 ZIP（.dcm、.dicom、.zip）。',
                      style: TextStyle(color: Colors.black54))),
              const SizedBox(height: 14),
              TextField(
                  controller: _folder,
                  decoration: const InputDecoration(labelText: '批次名称（可选）')),
              const SizedBox(height: 12),
              TextField(
                  controller: _notes,
                  maxLines: 3,
                  decoration: const InputDecoration(labelText: '备注（可选）')),
            ])),
        actions: <Widget>[
          TextButton(
              onPressed: () => Navigator.pop(context), child: const Text('取消')),
          FilledButton(
              onPressed: () => Navigator.pop(
                  context,
                  _DicomDraft(
                      folderName: _folder.text.trim(),
                      notes: _notes.text.trim())),
              child: const Text('选择文件')),
        ],
      );
}
