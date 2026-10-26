import 'package:flutter/material.dart';

import '../../models/models.dart';
import '../../shared/widgets.dart';
import 'doctor_api.dart';

class DoctorOverviewSection extends StatefulWidget {
  const DoctorOverviewSection({super.key, required this.api});

  final DoctorApi api;

  @override
  State<DoctorOverviewSection> createState() => _DoctorOverviewSectionState();
}

class _DoctorOverviewSectionState extends State<DoctorOverviewSection> {
  DoctorStats? _stats;
  String? _error;
  bool _loading = true;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final stats = await widget.api.loadStats();
      if (mounted) setState(() => _stats = stats);
    } on Object catch (error) {
      if (mounted) setState(() => _error = doctorErrorMessage(error));
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    if (_loading && _stats == null)
      return const LoadingView(label: '正在加载工作台数据…');
    if (_error != null && _stats == null)
      return ErrorView(message: _error!, onRetry: _load);
    final stats = _stats ?? const DoctorStats();
    return ListView(
      padding: const EdgeInsets.fromLTRB(20, 8, 20, 36),
      children: <Widget>[
        SectionTitle(
          title: '今日概览',
          subtitle: '关注患者活性和近期治疗记录，及时跟进需要帮助的人。',
          action: IconButton(
              tooltip: '刷新',
              onPressed: _loading ? null : _load,
              icon: const Icon(Icons.refresh_rounded)),
        ),
        const SizedBox(height: 20),
        LayoutBuilder(
          builder: (context, constraints) {
            final columns = constraints.maxWidth >= 920
                ? 4
                : constraints.maxWidth >= 500
                    ? 2
                    : 1;
            final gap = 14.0;
            final width =
                (constraints.maxWidth - gap * (columns - 1)) / columns;
            final items = <_MetricData>[
              _MetricData('患者总数', '${stats.totalPatients}', '已建立健康档案',
                  Icons.groups_rounded, const Color(0xff0b6e69)),
              _MetricData('低活性患者', '${stats.lowActivityPatients}', '基础活性低于 5%',
                  Icons.warning_amber_rounded, const Color(0xffd77b27)),
              _MetricData('累计注射', '${stats.totalRecords}', '平台记录总量',
                  Icons.vaccines_rounded, const Color(0xff4c68a1)),
              _MetricData('今日注射', '${stats.todayRecords}', '今天新增记录',
                  Icons.today_rounded, const Color(0xff8a5a35)),
            ];
            return Wrap(
              spacing: gap,
              runSpacing: gap,
              children: items
                  .map((item) =>
                      SizedBox(width: width, child: _MetricCard(item: item)))
                  .toList(),
            );
          },
        ),
        const SizedBox(height: 18),
        MedicalCard(
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              DecoratedBox(
                decoration: BoxDecoration(
                    color: Theme.of(context).colorScheme.primaryContainer,
                    shape: BoxShape.circle),
                child: const Padding(
                    padding: EdgeInsets.all(12),
                    child: Icon(Icons.shield_outlined)),
              ),
              const SizedBox(width: 14),
              const Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: <Widget>[
                    Text('安全提示', style: TextStyle(fontWeight: FontWeight.w800)),
                    SizedBox(height: 6),
                    Text(
                        '工作台仅提供只读患者与注射资料；回复留言时，身份由当前医生会话自动带入。请不要在分享的链接中添加 token。',
                        style: TextStyle(color: Colors.black54, height: 1.5)),
                  ],
                ),
              ),
            ],
          ),
        ),
        if (_error != null) ...<Widget>[
          const SizedBox(height: 14),
          _InlineError(message: _error!)
        ],
      ],
    );
  }
}

class DoctorPatientsSection extends StatefulWidget {
  const DoctorPatientsSection({super.key, required this.api});

  final DoctorApi api;

  @override
  State<DoctorPatientsSection> createState() => _DoctorPatientsSectionState();
}

class _DoctorPatientsSectionState extends State<DoctorPatientsSection> {
  final _search = TextEditingController();
  final _province = TextEditingController();
  DoctorPage<Patient>? _page;
  String _type = '';
  int _currentPage = 1;
  String? _error;
  bool _loading = true;

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void dispose() {
    _search.dispose();
    _province.dispose();
    super.dispose();
  }

  Future<void> _load({int? page}) async {
    setState(() {
      _loading = true;
      _error = null;
      if (page != null) _currentPage = page;
    });
    try {
      final value = await widget.api.listPatients(
        page: _currentPage,
        search: _search.text,
        type: _type,
        province: _province.text,
      );
      if (mounted) setState(() => _page = value);
    } on Object catch (error) {
      if (mounted) setState(() => _error = doctorErrorMessage(error));
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<void> _showDetail(Patient patient) async {
    showDialog<void>(
      context: context,
      builder: (context) =>
          _PatientDetailDialog(api: widget.api, patient: patient),
    );
  }

  @override
  Widget build(BuildContext context) => ListView(
        padding: const EdgeInsets.fromLTRB(20, 8, 20, 36),
        children: <Widget>[
          SectionTitle(title: '患者档案', subtitle: '只读查看患者基础资料与该患者的注射记录。'),
          const SizedBox(height: 18),
          _PatientFilters(
            search: _search,
            province: _province,
            type: _type,
            loading: _loading,
            onTypeChanged: (value) {
              setState(() => _type = value ?? '');
              _load(page: 1);
            },
            onSubmit: () => _load(page: 1),
          ),
          const SizedBox(height: 18),
          if (_error != null && _page == null)
            ErrorView(message: _error!, onRetry: _load),
          if (_page != null) ...<Widget>[
            _ResultSummary(label: '共 ${_page!.total} 位患者', loading: _loading),
            const SizedBox(height: 10),
            if (_page!.items.isEmpty)
              const SizedBox(
                  height: 280,
                  child: EmptyState(
                      title: '没有找到患者', description: '可以调整姓名、手机号、类型或省份筛选条件。'))
            else
              ..._page!.items.map((patient) => Padding(
                  padding: const EdgeInsets.only(bottom: 10),
                  child: _PatientCard(
                      patient: patient, onTap: () => _showDetail(patient)))),
            _Pager(page: _page!, onPage: _load),
          ],
          if (_error != null && _page != null) ...<Widget>[
            const SizedBox(height: 10),
            _InlineError(message: _error!)
          ],
        ],
      );
}

class DoctorRecordsSection extends StatefulWidget {
  const DoctorRecordsSection({super.key, required this.api});

  final DoctorApi api;

  @override
  State<DoctorRecordsSection> createState() => _DoctorRecordsSectionState();
}

class _DoctorRecordsSectionState extends State<DoctorRecordsSection> {
  final _patientName = TextEditingController();
  final _dateFrom = TextEditingController();
  final _dateTo = TextEditingController();
  DoctorPage<InjectionRecord>? _page;
  String _factorType = '';
  int _currentPage = 1;
  bool _loading = true;
  String? _error;

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void dispose() {
    _patientName.dispose();
    _dateFrom.dispose();
    _dateTo.dispose();
    super.dispose();
  }

  Future<void> _load({int? page}) async {
    setState(() {
      _loading = true;
      _error = null;
      if (page != null) _currentPage = page;
    });
    try {
      final value = await widget.api.listRecords(
        page: _currentPage,
        patientName: _patientName.text,
        factorType: _factorType,
        dateFrom: _dateFrom.text,
        dateTo: _dateTo.text,
      );
      if (mounted) setState(() => _page = value);
    } on Object catch (error) {
      if (mounted) setState(() => _error = doctorErrorMessage(error));
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  @override
  Widget build(BuildContext context) => ListView(
        padding: const EdgeInsets.fromLTRB(20, 8, 20, 36),
        children: <Widget>[
          SectionTitle(title: '注射记录', subtitle: '按患者、凝血因子和日期筛选治疗记录。'),
          const SizedBox(height: 18),
          _RecordFilters(
            patientName: _patientName,
            dateFrom: _dateFrom,
            dateTo: _dateTo,
            factorType: _factorType,
            loading: _loading,
            onFactorChanged: (value) {
              setState(() => _factorType = value ?? '');
              _load(page: 1);
            },
            onSubmit: () => _load(page: 1),
          ),
          const SizedBox(height: 18),
          if (_error != null && _page == null)
            ErrorView(message: _error!, onRetry: _load),
          if (_page != null) ...<Widget>[
            _ResultSummary(label: '共 ${_page!.total} 条记录', loading: _loading),
            const SizedBox(height: 10),
            if (_page!.items.isEmpty)
              const SizedBox(
                  height: 280,
                  child: EmptyState(
                      title: '没有找到注射记录', description: '可以调整筛选条件后重新查询。'))
            else
              LayoutBuilder(
                builder: (context, constraints) => constraints.maxWidth >= 780
                    ? _RecordTable(records: _page!.items)
                    : Column(
                        children: _page!.items
                            .map((record) => Padding(
                                padding: const EdgeInsets.only(bottom: 10),
                                child: _RecordCard(record: record)))
                            .toList()),
              ),
            _Pager(page: _page!, onPage: _load),
          ],
          if (_error != null && _page != null) ...<Widget>[
            const SizedBox(height: 10),
            _InlineError(message: _error!)
          ],
        ],
      );
}

class DoctorMessagesSection extends StatefulWidget {
  const DoctorMessagesSection(
      {super.key, required this.api, required this.doctorId});

  final DoctorApi api;
  final int doctorId;

  @override
  State<DoctorMessagesSection> createState() => _DoctorMessagesSectionState();
}

class _DoctorMessagesSectionState extends State<DoctorMessagesSection> {
  DoctorMessages? _result;
  String _department = 'all';
  String _antibody = 'all';
  String _status = 'all';
  int _currentPage = 1;
  bool _loading = true;
  String? _error;

  static const departments = <String, String>{
    'all': '全部科室',
    '血液内科': '血液内科',
    '关节与运动医学科': '关节与运动医学科',
    '康复科': '康复科',
    '普通外科': '普通外科',
    '牙科': '牙科',
    '心理与精神科': '心理与精神科',
    '神经内科或外科': '神经内科或外科',
  };

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load({int? page}) async {
    setState(() {
      _loading = true;
      _error = null;
      if (page != null) _currentPage = page;
    });
    try {
      final value = await widget.api.listMessages(
        page: _currentPage,
        department: _department,
        antibody: _antibody,
        status: _status,
      );
      if (mounted) setState(() => _result = value);
    } on Object catch (error) {
      if (mounted) setState(() => _error = doctorErrorMessage(error));
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<void> _openMessage(MedicalMessage message) async {
    await showDialog<void>(
      context: context,
      builder: (context) => _MessageDetailDialog(
          api: widget.api, doctorId: widget.doctorId, message: message),
    );
    if (mounted) _load(page: _currentPage);
  }

  @override
  Widget build(BuildContext context) => ListView(
        padding: const EdgeInsets.fromLTRB(20, 8, 20, 36),
        children: <Widget>[
          SectionTitle(
            title: '患者留言',
            subtitle: '查看患者描述并回复待处理留言。',
            action: IconButton(
                tooltip: '刷新',
                onPressed: _loading ? null : _load,
                icon: const Icon(Icons.refresh_rounded)),
          ),
          const SizedBox(height: 18),
          _MessageFilters(
            department: _department,
            antibody: _antibody,
            status: _status,
            loading: _loading,
            onDepartment: (value) {
              setState(() => _department = value ?? 'all');
              _load(page: 1);
            },
            onAntibody: (value) {
              setState(() => _antibody = value ?? 'all');
              _load(page: 1);
            },
            onStatus: (value) {
              setState(() => _status = value ?? 'all');
              _load(page: 1);
            },
          ),
          const SizedBox(height: 14),
          if (_result != null) _MessageStats(statistics: _result!.statistics),
          const SizedBox(height: 14),
          if (_error != null && _result == null)
            ErrorView(message: _error!, onRetry: _load),
          if (_result != null) ...<Widget>[
            _ResultSummary(label: '共 ${_result!.total} 条留言', loading: _loading),
            const SizedBox(height: 10),
            if (_result!.items.isEmpty)
              const SizedBox(
                  height: 250,
                  child: EmptyState(
                      title: '暂时没有留言', description: '符合当前筛选条件的留言会显示在这里。'))
            else
              ..._result!.items.map((message) => Padding(
                  padding: const EdgeInsets.only(bottom: 10),
                  child: _MessageCard(
                      message: message, onTap: () => _openMessage(message)))),
            _MessagePager(result: _result!, onPage: _load),
          ],
          if (_error != null && _result != null) ...<Widget>[
            const SizedBox(height: 10),
            _InlineError(message: _error!)
          ],
        ],
      );
}

class DoctorProfileSection extends StatefulWidget {
  const DoctorProfileSection(
      {super.key, required this.api, required this.doctorId});

  final DoctorApi api;
  final int doctorId;

  @override
  State<DoctorProfileSection> createState() => _DoctorProfileSectionState();
}

class _DoctorProfileSectionState extends State<DoctorProfileSection> {
  Doctor? _doctor;
  String? _error;
  bool _loading = true;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final doctor = await widget.api.doctorInfo(widget.doctorId);
      if (mounted) setState(() => _doctor = doctor);
    } on Object catch (error) {
      if (mounted) setState(() => _error = doctorErrorMessage(error));
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    if (_loading && _doctor == null)
      return const LoadingView(label: '正在加载个人资料…');
    if (_error != null && _doctor == null)
      return ErrorView(message: _error!, onRetry: _load);
    final doctor = _doctor ?? const Doctor(id: 0);
    return ListView(
      padding: const EdgeInsets.fromLTRB(20, 8, 20, 36),
      children: <Widget>[
        SectionTitle(
            title: '个人资料',
            subtitle: '以下信息来自当前医生账号，仅支持查看。',
            action: IconButton(
                tooltip: '刷新',
                onPressed: _loading ? null : _load,
                icon: const Icon(Icons.refresh_rounded))),
        const SizedBox(height: 20),
        MedicalCard(
          padding: const EdgeInsets.all(26),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Row(children: <Widget>[
                CircleAvatar(
                    radius: 30,
                    backgroundColor:
                        Theme.of(context).colorScheme.primaryContainer,
                    child: Icon(Icons.medical_services_rounded,
                        color: Theme.of(context).colorScheme.primary,
                        size: 30)),
                const SizedBox(width: 14),
                Expanded(
                    child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: <Widget>[
                      Text(doctor.name.isEmpty ? '未命名医生' : doctor.name,
                          style: Theme.of(context)
                              .textTheme
                              .titleLarge
                              ?.copyWith(fontWeight: FontWeight.w800)),
                      const SizedBox(height: 5),
                      StatusChip(
                          label: doctor.status ? '账号正常' : '已停用',
                          color: doctor.status
                              ? const Color(0xff0b6e69)
                              : Colors.redAccent)
                    ])),
              ]),
              const SizedBox(height: 24),
              _InfoGrid(fields: <MapEntry<String, String>>[
                MapEntry<String, String>(
                    '医生编号', doctor.id > 0 ? '${doctor.id}' : '未提供'),
                MapEntry<String, String>('联系电话', _display(doctor.phone)),
                MapEntry<String, String>('所属医院', _display(doctor.hospital)),
                MapEntry<String, String>('所属科室', _display(doctor.department)),
              ]),
            ],
          ),
        ),
        if (_error != null) ...<Widget>[
          const SizedBox(height: 12),
          _InlineError(message: _error!)
        ],
      ],
    );
  }
}

class _MetricData {
  const _MetricData(
      this.title, this.value, this.caption, this.icon, this.color);
  final String title;
  final String value;
  final String caption;
  final IconData icon;
  final Color color;
}

class _MetricCard extends StatelessWidget {
  const _MetricCard({required this.item});
  final _MetricData item;

  @override
  Widget build(BuildContext context) => MedicalCard(
        padding: const EdgeInsets.all(18),
        child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Row(children: <Widget>[
                DecoratedBox(
                    decoration: BoxDecoration(
                        color: item.color.withAlpha(22),
                        borderRadius: BorderRadius.circular(12)),
                    child: Padding(
                        padding: const EdgeInsets.all(10),
                        child: Icon(item.icon, color: item.color))),
                const Spacer(),
                Text(item.title,
                    style: const TextStyle(
                        color: Colors.black54, fontWeight: FontWeight.w600))
              ]),
              const SizedBox(height: 18),
              Text(item.value,
                  style: Theme.of(context).textTheme.headlineMedium?.copyWith(
                      fontWeight: FontWeight.w900, color: item.color)),
              const SizedBox(height: 4),
              Text(item.caption,
                  style: const TextStyle(color: Colors.black54, fontSize: 12)),
            ]),
      );
}

class _PatientFilters extends StatelessWidget {
  const _PatientFilters(
      {required this.search,
      required this.province,
      required this.type,
      required this.loading,
      required this.onTypeChanged,
      required this.onSubmit});
  final TextEditingController search;
  final TextEditingController province;
  final String type;
  final bool loading;
  final ValueChanged<String?> onTypeChanged;
  final VoidCallback onSubmit;

  @override
  Widget build(BuildContext context) => MedicalCard(
        padding: const EdgeInsets.all(16),
        child: LayoutBuilder(builder: (context, constraints) {
          final compact = constraints.maxWidth < 680;
          final fields = <Widget>[
            TextField(
                controller: search,
                textInputAction: TextInputAction.search,
                onSubmitted: (_) => onSubmit(),
                decoration: const InputDecoration(
                    labelText: '姓名或手机号',
                    prefixIcon: Icon(Icons.search_rounded))),
            DropdownButtonFormField<String>(
                initialValue: type,
                decoration: const InputDecoration(labelText: '血友病类型'),
                items: const <DropdownMenuItem<String>>[
                  DropdownMenuItem(value: '', child: Text('全部类型')),
                  DropdownMenuItem(value: 'A', child: Text('血友病 A')),
                  DropdownMenuItem(value: 'B', child: Text('血友病 B')),
                  DropdownMenuItem(value: 'VWD', child: Text('VWD'))
                ],
                onChanged: onTypeChanged),
            TextField(
                controller: province,
                onSubmitted: (_) => onSubmit(),
                decoration: const InputDecoration(
                    labelText: '省份',
                    prefixIcon: Icon(Icons.location_on_outlined))),
          ];
          return compact
              ? Column(children: <Widget>[
                  ...fields.map((field) => Padding(
                      padding: const EdgeInsets.only(bottom: 10),
                      child: field)),
                  SizedBox(
                      width: double.infinity,
                      child:
                          _FilterButton(loading: loading, onPressed: onSubmit))
                ])
              : Row(children: <Widget>[
                  for (var index = 0; index < fields.length; index++)
                    Expanded(
                        child: Padding(
                            padding: EdgeInsets.only(
                                right: index == fields.length - 1 ? 0 : 10),
                            child: fields[index])),
                  const SizedBox(width: 10),
                  _FilterButton(loading: loading, onPressed: onSubmit)
                ]);
        }),
      );
}

class _RecordFilters extends StatelessWidget {
  const _RecordFilters(
      {required this.patientName,
      required this.dateFrom,
      required this.dateTo,
      required this.factorType,
      required this.loading,
      required this.onFactorChanged,
      required this.onSubmit});
  final TextEditingController patientName;
  final TextEditingController dateFrom;
  final TextEditingController dateTo;
  final String factorType;
  final bool loading;
  final ValueChanged<String?> onFactorChanged;
  final VoidCallback onSubmit;

  @override
  Widget build(BuildContext context) => MedicalCard(
        padding: const EdgeInsets.all(16),
        child: LayoutBuilder(builder: (context, constraints) {
          final fields = <Widget>[
            TextField(
                controller: patientName,
                onSubmitted: (_) => onSubmit(),
                decoration: const InputDecoration(
                    labelText: '患者姓名',
                    prefixIcon: Icon(Icons.person_search_outlined))),
            DropdownButtonFormField<String>(
                initialValue: factorType,
                decoration: const InputDecoration(labelText: '凝血因子'),
                items: const <DropdownMenuItem<String>>[
                  DropdownMenuItem(value: '', child: Text('全部因子')),
                  DropdownMenuItem(value: 'VIII', child: Text('因子 VIII')),
                  DropdownMenuItem(value: 'IX', child: Text('因子 IX')),
                  DropdownMenuItem(value: '其他', child: Text('其他'))
                ],
                onChanged: onFactorChanged),
            TextField(
                controller: dateFrom,
                keyboardType: TextInputType.datetime,
                onSubmitted: (_) => onSubmit(),
                decoration: const InputDecoration(
                    labelText: '开始日期',
                    hintText: 'YYYY-MM-DD',
                    prefixIcon: Icon(Icons.date_range_outlined))),
            TextField(
                controller: dateTo,
                keyboardType: TextInputType.datetime,
                onSubmitted: (_) => onSubmit(),
                decoration: const InputDecoration(
                    labelText: '结束日期',
                    hintText: 'YYYY-MM-DD',
                    prefixIcon: Icon(Icons.event_outlined))),
          ];
          final compact = constraints.maxWidth < 680;
          return compact
              ? Column(children: <Widget>[
                  ...fields.map((field) => Padding(
                      padding: const EdgeInsets.only(bottom: 10),
                      child: field)),
                  SizedBox(
                      width: double.infinity,
                      child:
                          _FilterButton(loading: loading, onPressed: onSubmit))
                ])
              : Wrap(
                  spacing: 10,
                  runSpacing: 10,
                  crossAxisAlignment: WrapCrossAlignment.center,
                  children: <Widget>[
                      ...fields.map((field) => SizedBox(
                          width: (constraints.maxWidth - 70) / 4,
                          child: field)),
                      _FilterButton(loading: loading, onPressed: onSubmit)
                    ]);
        }),
      );
}

class _MessageFilters extends StatelessWidget {
  const _MessageFilters(
      {required this.department,
      required this.antibody,
      required this.status,
      required this.loading,
      required this.onDepartment,
      required this.onAntibody,
      required this.onStatus});
  final String department;
  final String antibody;
  final String status;
  final bool loading;
  final ValueChanged<String?> onDepartment;
  final ValueChanged<String?> onAntibody;
  final ValueChanged<String?> onStatus;

  @override
  Widget build(BuildContext context) => MedicalCard(
        padding: const EdgeInsets.all(16),
        child: LayoutBuilder(builder: (context, constraints) {
          final compact = constraints.maxWidth < 650;
          final fields = <Widget>[
            DropdownButtonFormField<String>(
                initialValue: department,
                decoration: const InputDecoration(labelText: '科室'),
                items: _DoctorMessagesSectionState.departments.entries
                    .map((entry) => DropdownMenuItem(
                        value: entry.key,
                        child:
                            Text(entry.value, overflow: TextOverflow.ellipsis)))
                    .toList(),
                onChanged: onDepartment),
            DropdownButtonFormField<String>(
                initialValue: antibody,
                decoration: const InputDecoration(labelText: '抗体'),
                items: const <DropdownMenuItem<String>>[
                  DropdownMenuItem(value: 'all', child: Text('全部')),
                  DropdownMenuItem(value: 'yes', child: Text('有抗体')),
                  DropdownMenuItem(value: 'no', child: Text('无抗体'))
                ],
                onChanged: onAntibody),
            DropdownButtonFormField<String>(
                initialValue: status,
                decoration: const InputDecoration(labelText: '状态'),
                items: const <DropdownMenuItem<String>>[
                  DropdownMenuItem(value: 'all', child: Text('全部状态')),
                  DropdownMenuItem(value: 'pending', child: Text('待回复')),
                  DropdownMenuItem(value: 'replied', child: Text('已回复'))
                ],
                onChanged: onStatus),
          ];
          return compact
              ? Column(
                  children: fields
                      .map((field) => Padding(
                          padding: const EdgeInsets.only(bottom: 10),
                          child: field))
                      .toList())
              : Row(
                  children: fields
                      .map((field) => Expanded(
                          child: Padding(
                              padding: const EdgeInsets.only(right: 10),
                              child: field)))
                      .toList());
        }),
      );
}

class _FilterButton extends StatelessWidget {
  const _FilterButton({required this.loading, required this.onPressed});
  final bool loading;
  final VoidCallback onPressed;
  @override
  Widget build(BuildContext context) => ElevatedButton.icon(
      onPressed: loading ? null : onPressed,
      icon: loading
          ? const SizedBox(
              width: 18,
              height: 18,
              child: CircularProgressIndicator(strokeWidth: 2))
          : const Icon(Icons.filter_alt_outlined),
      label: const Text('查询'));
}

class _PatientCard extends StatelessWidget {
  const _PatientCard({required this.patient, required this.onTap});
  final Patient patient;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) => MedicalCard(
        padding: const EdgeInsets.symmetric(horizontal: 18, vertical: 15),
        child: InkWell(
          onTap: onTap,
          borderRadius: BorderRadius.circular(14),
          child: Row(children: <Widget>[
            CircleAvatar(
                backgroundColor: Theme.of(context).colorScheme.primaryContainer,
                child: Text(
                    patient.name.isEmpty ? '?' : patient.name.substring(0, 1),
                    style: TextStyle(
                        color: Theme.of(context).colorScheme.primary,
                        fontWeight: FontWeight.w800))),
            const SizedBox(width: 14),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Text(patient.name.isEmpty ? '未命名患者' : patient.name,
                      style: const TextStyle(fontWeight: FontWeight.w800)),
                  const SizedBox(height: 4),
                  Text(
                    '${_display(patient.phone)} · ${_display(patient.province)}${patient.city == null || patient.city!.isEmpty ? '' : ' ${patient.city}'}',
                    style: const TextStyle(color: Colors.black54, fontSize: 13),
                  ),
                ],
              ),
            ),
            Wrap(spacing: 6, children: <Widget>[
              if (patient.hemophiliaType != null)
                StatusChip(label: patient.hemophiliaType!),
              if (patient.inhibitor)
                const StatusChip(label: '有抑制物', color: Colors.deepOrange)
            ]),
            const SizedBox(width: 10),
            const Icon(Icons.chevron_right_rounded, color: Colors.black45),
          ]),
        ),
      );
}

class _RecordCard extends StatelessWidget {
  const _RecordCard({required this.record});
  final InjectionRecord record;
  @override
  Widget build(BuildContext context) => MedicalCard(
        padding: const EdgeInsets.all(18),
        child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Row(children: <Widget>[
                Expanded(
                    child: Text(_display(record.patientName),
                        style: const TextStyle(fontWeight: FontWeight.w800))),
                if (record.factorType != null)
                  StatusChip(label: record.factorType!)
              ]),
              const SizedBox(height: 13),
              _InfoGrid(fields: <MapEntry<String, String>>[
                MapEntry<String, String>('注射时间', _date(record.injectionTime)),
                MapEntry<String, String>(
                    '剂量',
                    record.injectionDosage == null
                        ? '未提供'
                        : '${record.injectionDosage} IU'),
                MapEntry<String, String>(
                    '注射部位', _display(record.injectionSite)),
                MapEntry<String, String>(
                    '注射后活性',
                    record.postInjectionActivity == null
                        ? '未提供'
                        : '${record.postInjectionActivity}%'),
              ]),
              if (record.notes != null && record.notes!.isNotEmpty) ...<Widget>[
                const Divider(height: 25),
                Text(record.notes!,
                    style: const TextStyle(color: Colors.black54))
              ],
            ]),
      );
}

class _RecordTable extends StatelessWidget {
  const _RecordTable({required this.records});
  final List<InjectionRecord> records;
  @override
  Widget build(BuildContext context) => MedicalCard(
        padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 6),
        child: SingleChildScrollView(
          scrollDirection: Axis.horizontal,
          child: DataTable(
            columns: const <DataColumn>[
              DataColumn(label: Text('患者')),
              DataColumn(label: Text('注射时间')),
              DataColumn(label: Text('因子')),
              DataColumn(label: Text('剂量')),
              DataColumn(label: Text('注射部位')),
              DataColumn(label: Text('注射后活性'))
            ],
            rows: records
                .map((record) => DataRow(cells: <DataCell>[
                      DataCell(Text(_display(record.patientName))),
                      DataCell(Text(_date(record.injectionTime))),
                      DataCell(Text(_display(record.factorType))),
                      DataCell(Text(record.injectionDosage == null
                          ? '—'
                          : '${record.injectionDosage} IU')),
                      DataCell(Text(_display(record.injectionSite))),
                      DataCell(Text(record.postInjectionActivity == null
                          ? '—'
                          : '${record.postInjectionActivity}%'))
                    ]))
                .toList(),
          ),
        ),
      );
}

class _MessageCard extends StatelessWidget {
  const _MessageCard({required this.message, required this.onTap});
  final MedicalMessage message;
  final VoidCallback onTap;
  @override
  Widget build(BuildContext context) => MedicalCard(
        padding: const EdgeInsets.all(18),
        child: InkWell(
          onTap: onTap,
          borderRadius: BorderRadius.circular(14),
          child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                Row(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: <Widget>[
                      Expanded(
                          child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: <Widget>[
                            Text(
                                message.patientName.isEmpty
                                    ? '匿名患者'
                                    : message.patientName,
                                style: const TextStyle(
                                    fontWeight: FontWeight.w800)),
                            const SizedBox(height: 4),
                            Text(
                                '${_date(message.createdAt)} · ${_display(message.department)}',
                                style: const TextStyle(
                                    color: Colors.black54, fontSize: 12))
                          ])),
                      StatusChip(
                          label: _statusLabel(message.status),
                          color: message.status == 'replied'
                              ? const Color(0xff0b6e69)
                              : const Color(0xffd77b27))
                    ]),
                const SizedBox(height: 12),
                Text(message.content.isEmpty ? '（患者未填写文字内容）' : message.content,
                    maxLines: 3,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(height: 1.5)),
                const SizedBox(height: 12),
                Wrap(spacing: 7, runSpacing: 7, children: <Widget>[
                  StatusChip(
                      label: message.antibody == 'yes' ? '有抗体' : '无抗体',
                      color: message.antibody == 'yes'
                          ? Colors.deepOrange
                          : Colors.blueGrey),
                  if (message.images.isNotEmpty)
                    StatusChip(
                        label: '${message.images.length} 个图片 URL',
                        color: Colors.indigo),
                  if (message.dicomBatchId != null)
                    const StatusChip(label: '含 DICOM', color: Colors.purple)
                ]),
                if (message.reply != null) ...<Widget>[
                  const Divider(height: 25),
                  Row(children: <Widget>[
                    const Icon(Icons.reply_rounded,
                        size: 18, color: Color(0xff0b6e69)),
                    const SizedBox(width: 7),
                    Text('医生回复：${message.reply!.content}',
                        maxLines: 2,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(
                            color: Color(0xff0b6e69),
                            fontWeight: FontWeight.w600))
                  ])
                ],
                const SizedBox(height: 10),
                Align(
                    alignment: Alignment.centerRight,
                    child: Text('查看详情  ›',
                        style: TextStyle(
                            color: Theme.of(context).colorScheme.primary,
                            fontWeight: FontWeight.w700))),
              ]),
        ),
      );
}

class _MessageStats extends StatelessWidget {
  const _MessageStats({required this.statistics});
  final MessageStatistics statistics;
  @override
  Widget build(BuildContext context) =>
      Wrap(spacing: 8, runSpacing: 8, children: <Widget>[
        StatusChip(
            label: '全部 ${statistics.total}', color: const Color(0xff4c68a1)),
        StatusChip(
            label: '待回复 ${statistics.pending}', color: const Color(0xffd77b27)),
        StatusChip(
            label: '已回复 ${statistics.replied}', color: const Color(0xff0b6e69)),
        StatusChip(
            label: '今日新增 ${statistics.todayNew}',
            color: const Color(0xff8a5a35))
      ]);
}

class _PatientDetailDialog extends StatefulWidget {
  const _PatientDetailDialog({required this.api, required this.patient});
  final DoctorApi api;
  final Patient patient;
  @override
  State<_PatientDetailDialog> createState() => _PatientDetailDialogState();
}

class _PatientDetailDialogState extends State<_PatientDetailDialog> {
  Patient? _detail;
  List<InjectionRecord>? _records;
  String? _error;
  bool _loading = true;
  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      final values = await Future.wait<Object>(<Future<Object>>[
        widget.api.patientDetail(widget.patient.id),
        widget.api.patientRecords(widget.patient.id)
      ]);
      if (mounted)
        setState(() {
          _detail = values[0] as Patient;
          _records = values[1] as List<InjectionRecord>;
        });
    } on Object catch (error) {
      if (mounted) setState(() => _error = doctorErrorMessage(error));
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final patient = _detail ?? widget.patient;
    return AlertDialog(
      title: Text(patient.name.isEmpty ? '患者详情' : patient.name),
      content: SizedBox(
          width: 640,
          child: _loading
              ? const SizedBox(
                  height: 180, child: LoadingView(label: '正在加载详情…'))
              : SingleChildScrollView(
                  child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: <Widget>[
                      if (_error != null) _InlineError(message: _error!),
                      _InfoGrid(fields: <MapEntry<String, String>>[
                        MapEntry<String, String>('患者编号', '${patient.id}'),
                        MapEntry<String, String>(
                            '手机号', _display(patient.phone)),
                        MapEntry<String, String>('性别 / 年龄',
                            '${_gender(patient.gender)} / ${patient.age == null ? '未提供' : '${patient.age} 岁'}'),
                        MapEntry<String, String>(
                            '类型', _display(patient.hemophiliaType)),
                        MapEntry<String, String>('地区',
                            '${_display(patient.province)} ${_display(patient.city)}'),
                        MapEntry<String, String>(
                            '基础活性',
                            patient.baselineActivity == null
                                ? '未提供'
                                : '${patient.baselineActivity}%'),
                        MapEntry<String, String>(
                            '体重',
                            patient.weight == null
                                ? '未提供'
                                : '${patient.weight} kg'),
                        MapEntry<String, String>(
                            '抑制物', patient.inhibitor ? '有' : '无'),
                      ]),
                      const Divider(height: 30),
                      Text('最近注射记录（${_records?.length ?? 0}）',
                          style: const TextStyle(fontWeight: FontWeight.w800)),
                      const SizedBox(height: 8),
                      if (_records == null || _records!.isEmpty)
                        const Text('暂无记录',
                            style: TextStyle(color: Colors.black54))
                      else
                        ..._records!.take(5).map((record) => ListTile(
                            contentPadding: EdgeInsets.zero,
                            dense: true,
                            leading: const Icon(Icons.vaccines_outlined),
                            title: Text(
                                '${_date(record.injectionTime)} · ${_display(record.factorType)}'),
                            subtitle: Text(
                                '剂量 ${record.injectionDosage == null ? '未提供' : '${record.injectionDosage} IU'}'))),
                    ]))),
      actions: <Widget>[
        TextButton(
            onPressed: () => Navigator.pop(context), child: const Text('关闭'))
      ],
    );
  }
}

class _MessageDetailDialog extends StatefulWidget {
  const _MessageDetailDialog(
      {required this.api, required this.doctorId, required this.message});
  final DoctorApi api;
  final int doctorId;
  final MedicalMessage message;
  @override
  State<_MessageDetailDialog> createState() => _MessageDetailDialogState();
}

class _MessageDetailDialogState extends State<_MessageDetailDialog> {
  final _reply = TextEditingController();
  bool _busy = false;
  String? _error;
  @override
  void dispose() {
    _reply.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    if (_reply.text.trim().isEmpty) {
      setState(() => _error = '请输入回复内容');
      return;
    }
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await widget.api.replyMessage(
          messageId: widget.message.id,
          doctorId: widget.doctorId,
          content: _reply.text);
      if (!mounted) return;
      ScaffoldMessenger.of(context)
          .showSnackBar(const SnackBar(content: Text('回复成功')));
      Navigator.pop(context);
    } on Object catch (error) {
      if (mounted) setState(() => _error = doctorErrorMessage(error));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) => AlertDialog(
        title: Row(children: <Widget>[
          Expanded(
              child: Text(widget.message.patientName.isEmpty
                  ? '留言详情'
                  : '${widget.message.patientName}的留言')),
          StatusChip(
              label: _statusLabel(widget.message.status),
              color: widget.message.status == 'replied'
                  ? const Color(0xff0b6e69)
                  : const Color(0xffd77b27))
        ]),
        content: SizedBox(
            width: 660,
            child: SingleChildScrollView(
                child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: <Widget>[
                  _InfoGrid(fields: <MapEntry<String, String>>[
                    MapEntry<String, String>(
                        '患者电话', _display(widget.message.phone)),
                    MapEntry<String, String>(
                        '年龄',
                        widget.message.age == null
                            ? '未提供'
                            : '${widget.message.age} 岁'),
                    MapEntry<String, String>(
                        '科室', _display(widget.message.department)),
                    MapEntry<String, String>(
                        '抗体', widget.message.antibody == 'yes' ? '有' : '无'),
                    MapEntry<String, String>(
                        '医保类型', _display(widget.message.medicalInsuranceType)),
                    MapEntry<String, String>(
                        '提交时间', _date(widget.message.createdAt))
                  ]),
                  const Divider(height: 28),
                  const Text('患者描述',
                      style: TextStyle(fontWeight: FontWeight.w800)),
                  const SizedBox(height: 8),
                  SelectableText(
                      widget.message.content.isEmpty
                          ? '（患者未填写文字内容）'
                          : widget.message.content,
                      style: const TextStyle(height: 1.55)),
                  if (widget.message.images.isNotEmpty) ...<Widget>[
                    const SizedBox(height: 18),
                    const Text('图片 URL（仅显示文本）',
                        style: TextStyle(fontWeight: FontWeight.w800)),
                    const SizedBox(height: 6),
                    ...widget.message.images.map((url) => Padding(
                        padding: const EdgeInsets.only(bottom: 6),
                        child: SelectableText(url,
                            style: TextStyle(
                                color: Theme.of(context).colorScheme.primary,
                                fontSize: 12))))
                  ],
                  if (widget.message.dicomBatchId != null &&
                      widget.message.dicomBatchId!.isNotEmpty) ...<Widget>[
                    _LegacyDicom(batchId: widget.message.dicomBatchId!)
                  ],
                  if (widget.message.reply != null) ...<Widget>[
                    const Divider(height: 28),
                    const Text('已有回复',
                        style: TextStyle(fontWeight: FontWeight.w800)),
                    const SizedBox(height: 6),
                    SelectableText(widget.message.reply!.content,
                        style: const TextStyle(height: 1.5)),
                    if (widget.message.reply!.doctorName.isNotEmpty)
                      Text('回复医生：${widget.message.reply!.doctorName}',
                          style: const TextStyle(
                              color: Colors.black54, fontSize: 12))
                  ],
                  if (widget.message.reply == null) ...<Widget>[
                    const Divider(height: 28),
                    const Text('回复患者',
                        style: TextStyle(fontWeight: FontWeight.w800)),
                    const SizedBox(height: 8),
                    TextField(
                        controller: _reply,
                        minLines: 4,
                        maxLines: 8,
                        maxLength: 10000,
                        decoration:
                            const InputDecoration(hintText: '请输入专业、清晰的回复建议'))
                  ],
                  if (_error != null) ...<Widget>[
                    const SizedBox(height: 8),
                    _InlineError(message: _error!)
                  ],
                ]))),
        actions: <Widget>[
          TextButton(
              onPressed: _busy ? null : () => Navigator.pop(context),
              child: const Text('关闭')),
          if (widget.message.reply == null)
            PrimaryButton(
                label: '发送回复',
                icon: Icons.send_rounded,
                busy: _busy,
                onPressed: _submit)
        ],
      );
}

class _LegacyDicom extends StatelessWidget {
  const _LegacyDicom({required this.batchId});

  final String batchId;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(top: 18),
      child: DecoratedBox(
        decoration: BoxDecoration(
          color: Colors.purple.withAlpha(12),
          borderRadius: BorderRadius.circular(14),
        ),
        child: Padding(
          padding: const EdgeInsets.all(14),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              const Row(
                children: <Widget>[
                  Icon(Icons.image_search_outlined,
                      size: 19, color: Colors.purple),
                  SizedBox(width: 7),
                  Text(
                    'DICOM 影像批次',
                    style: TextStyle(
                      fontWeight: FontWeight.w800,
                      color: Colors.purple,
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 7),
              SelectableText('批次 ID：$batchId'),
              const SizedBox(height: 5),
              const Text(
                '医生端影像鉴权尚未迁移，请使用现有影像工作流；本页不传递 token。',
                style: TextStyle(color: Colors.black54, fontSize: 12),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _InfoGrid extends StatelessWidget {
  const _InfoGrid({required this.fields});
  final List<MapEntry<String, String>> fields;
  @override
  Widget build(BuildContext context) =>
      LayoutBuilder(builder: (context, constraints) {
        final columns = constraints.maxWidth >= 520 ? 2 : 1;
        final width = (constraints.maxWidth - (columns - 1) * 16) / columns;
        return Wrap(
            spacing: 16,
            runSpacing: 14,
            children: fields
                .map((field) => SizedBox(
                    width: width,
                    child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: <Widget>[
                          Text(field.key,
                              style: const TextStyle(
                                  color: Colors.black54, fontSize: 12)),
                          const SizedBox(height: 3),
                          Text(field.value,
                              style:
                                  const TextStyle(fontWeight: FontWeight.w600))
                        ])))
                .toList());
      });
}

class _Pager<T> extends StatelessWidget {
  const _Pager({required this.page, required this.onPage});
  final DoctorPage<T> page;
  final Future<void> Function({int? page}) onPage;
  @override
  Widget build(BuildContext context) =>
      _pagerBar(context, page.page, page.totalPages, onPage);
}

class _MessagePager extends StatelessWidget {
  const _MessagePager({required this.result, required this.onPage});
  final DoctorMessages result;
  final Future<void> Function({int? page}) onPage;
  @override
  Widget build(BuildContext context) =>
      _pagerBar(context, result.page, result.totalPages, onPage);
}

Widget _pagerBar(BuildContext context, int page, int totalPages,
    Future<void> Function({int? page}) onPage) {
  if (totalPages <= 1) return const SizedBox(height: 4);
  return Padding(
      padding: const EdgeInsets.only(top: 10),
      child:
          Row(mainAxisAlignment: MainAxisAlignment.center, children: <Widget>[
        IconButton(
            tooltip: '上一页',
            onPressed: page > 1 ? () => onPage(page: page - 1) : null,
            icon: const Icon(Icons.chevron_left_rounded)),
        Text('$page / $totalPages',
            style: const TextStyle(fontWeight: FontWeight.w700)),
        IconButton(
            tooltip: '下一页',
            onPressed: page < totalPages ? () => onPage(page: page + 1) : null,
            icon: const Icon(Icons.chevron_right_rounded))
      ]));
}

class _ResultSummary extends StatelessWidget {
  const _ResultSummary({required this.label, required this.loading});
  final String label;
  final bool loading;
  @override
  Widget build(BuildContext context) => Row(children: <Widget>[
        Text(label,
            style: const TextStyle(
                color: Colors.black54, fontWeight: FontWeight.w600)),
        if (loading) ...<Widget>[
          const SizedBox(width: 10),
          const SizedBox(
              width: 14,
              height: 14,
              child: CircularProgressIndicator(strokeWidth: 2))
        ]
      ]);
}

class _InlineError extends StatelessWidget {
  const _InlineError({required this.message});
  final String message;
  @override
  Widget build(BuildContext context) => DecoratedBox(
      decoration: BoxDecoration(
          color: Theme.of(context).colorScheme.errorContainer,
          borderRadius: BorderRadius.circular(12)),
      child: Padding(
          padding: const EdgeInsets.all(12),
          child: Row(children: <Widget>[
            Icon(Icons.error_outline_rounded,
                size: 19, color: Theme.of(context).colorScheme.error),
            const SizedBox(width: 8),
            Expanded(
                child: Text(message,
                    style:
                        TextStyle(color: Theme.of(context).colorScheme.error)))
          ])));
}

String _display(String? value) =>
    value == null || value.trim().isEmpty ? '未提供' : value;
String _date(DateTime? value) => value == null
    ? '未提供'
    : '${value.year}-${value.month.toString().padLeft(2, '0')}-${value.day.toString().padLeft(2, '0')} ${value.hour.toString().padLeft(2, '0')}:${value.minute.toString().padLeft(2, '0')}';
String _gender(String? value) => switch (value?.toLowerCase()) {
      'male' => '男',
      'female' => '女',
      _ => _display(value)
    };
String _statusLabel(String value) => switch (value) {
      'pending' => '待回复',
      'replied' => '已回复',
      'withdrawn' => '已撤回',
      _ => value.isEmpty ? '未知状态' : value
    };
