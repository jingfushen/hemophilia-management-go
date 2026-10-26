import 'package:flutter/material.dart';

import '../../core/api_client.dart';
import '../../core/app_controller.dart';
import '../../core/app_theme.dart';
import '../../shared/widgets.dart';
import 'admin_api.dart';
import 'admin_models.dart';

/// Responsive administrator workspace. The route is intentionally parameter
/// free so app.dart can use it as the /admin entry point.
class AdminShellPage extends StatefulWidget {
  const AdminShellPage({super.key});

  @override
  State<AdminShellPage> createState() => _AdminShellPageState();
}

class _AdminShellPageState extends State<AdminShellPage> {
  int _selected = 0;
  bool _dashboardLoading = false;
  bool _patientsLoading = false;
  bool _doctorsLoading = false;
  bool _messagesLoading = false;
  bool _logsLoading = false;
  bool _dashboardLoaded = false;
  bool _patientsLoaded = false;
  bool _doctorsLoaded = false;
  bool _messagesLoaded = false;
  bool _logsLoaded = false;
  bool _redirectScheduled = false;
  String? _dashboardError;
  String? _patientsError;
  String? _doctorsError;
  String? _messagesError;
  String? _logsError;
  String? _actionError;
  bool _actionBusy = false;

  AdminStats? _stats;
  List<AdminActivity> _activities = const <AdminActivity>[];
  List<AdminPatient> _patients = const <AdminPatient>[];
  List<AdminDoctor> _doctors = const <AdminDoctor>[];
  List<AdminMessage> _messages = const <AdminMessage>[];
  List<AdminLog> _logs = const <AdminLog>[];

  final _patientSearch = TextEditingController();
  final _patientProvince = TextEditingController();
  final _doctorSearch = TextEditingController();
  final _doctorHospital = TextEditingController();
  final _messageDepartment = TextEditingController();
  final _logFrom = TextEditingController();
  final _logTo = TextEditingController();
  String _patientType = '';
  String _messageStatus = '';
  String _logUserType = '';

  AdminApi get _api => AdminApi(AppController.of(context).api);

  bool get _hasAdminAccess => AppController.of(context).canAccess('admin');

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) => _loadDashboard());
  }

  @override
  void dispose() {
    for (final controller in <TextEditingController>[
      _patientSearch,
      _patientProvince,
      _doctorSearch,
      _doctorHospital,
      _messageDepartment,
      _logFrom,
      _logTo,
    ]) {
      controller.dispose();
    }
    super.dispose();
  }

  void _select(int value) {
    if (!mounted) return;
    setState(() => _selected = value);
    if (value == 0 && !_dashboardLoaded) _loadDashboard();
    if (value == 1 && !_patientsLoaded) _loadPatients();
    if (value == 2 && !_doctorsLoaded) _loadDoctors();
    if (value == 3 && !_messagesLoaded) _loadMessages();
    if (value == 4 && !_logsLoaded) _loadLogs();
  }

  Future<void> _loadDashboard() async {
    if (!_hasAdminAccess) {
      _scheduleAdminLoginRedirect();
      return;
    }
    if (_dashboardLoading) return;
    setState(() {
      _dashboardLoading = true;
      _dashboardError = null;
      _actionError = null;
    });
    try {
      final result = await Future.wait<dynamic>(
          <Future<dynamic>>[_api.stats(), _api.recentActivity()]);
      if (!mounted) return;
      setState(() {
        _stats = result[0] as AdminStats;
        _activities = result[1] as List<AdminActivity>;
        _dashboardLoaded = true;
      });
    } on Object catch (error) {
      if (mounted)
        setState(() => _dashboardError = _friendlyError(error, '暂时无法获取工作台概览'));
    } finally {
      if (mounted) setState(() => _dashboardLoading = false);
    }
  }

  Future<void> _loadPatients() async {
    if (!_hasAdminAccess) {
      _scheduleAdminLoginRedirect();
      return;
    }
    if (_patientsLoading) return;
    setState(() {
      _patientsLoading = true;
      _patientsError = null;
      _actionError = null;
    });
    try {
      final rows = await _api.patients(
          search: _patientSearch.text,
          type: _patientType,
          province: _patientProvince.text);
      if (!mounted) return;
      setState(() {
        _patients = rows;
        _patientsLoaded = true;
      });
    } on Object catch (error) {
      if (mounted)
        setState(() => _patientsError = _friendlyError(error, '暂时无法获取患者列表'));
    } finally {
      if (mounted) setState(() => _patientsLoading = false);
    }
  }

  Future<void> _loadDoctors() async {
    if (!_hasAdminAccess) {
      _scheduleAdminLoginRedirect();
      return;
    }
    if (_doctorsLoading) return;
    setState(() {
      _doctorsLoading = true;
      _doctorsError = null;
      _actionError = null;
    });
    try {
      final rows = await _api.doctors(
          search: _doctorSearch.text, hospital: _doctorHospital.text);
      if (!mounted) return;
      setState(() {
        _doctors = rows;
        _doctorsLoaded = true;
      });
    } on Object catch (error) {
      if (mounted)
        setState(() => _doctorsError = _friendlyError(error, '暂时无法获取医生列表'));
    } finally {
      if (mounted) setState(() => _doctorsLoading = false);
    }
  }

  Future<void> _loadMessages() async {
    if (!_hasAdminAccess) {
      _scheduleAdminLoginRedirect();
      return;
    }
    if (_messagesLoading) return;
    setState(() {
      _messagesLoading = true;
      _messagesError = null;
      _actionError = null;
    });
    try {
      final rows = await _api.messages(
          department: _messageDepartment.text, status: _messageStatus);
      if (!mounted) return;
      setState(() {
        _messages = rows;
        _messagesLoaded = true;
      });
    } on Object catch (error) {
      if (mounted)
        setState(() => _messagesError = _friendlyError(error, '暂时无法获取留言列表'));
    } finally {
      if (mounted) setState(() => _messagesLoading = false);
    }
  }

  Future<void> _loadLogs() async {
    if (!_hasAdminAccess) {
      _scheduleAdminLoginRedirect();
      return;
    }
    if (_logsLoading) return;
    setState(() {
      _logsLoading = true;
      _logsError = null;
      _actionError = null;
    });
    try {
      final rows = await _api.logs(
          userType: _logUserType, dateFrom: _logFrom.text, dateTo: _logTo.text);
      if (!mounted) return;
      setState(() {
        _logs = rows.take(100).toList(growable: false);
        _logsLoaded = true;
      });
    } on Object catch (error) {
      if (mounted)
        setState(() => _logsError = _friendlyError(error, '暂时无法获取系统日志'));
    } finally {
      if (mounted) setState(() => _logsLoading = false);
    }
  }

  String _friendlyError(Object error, String fallback) {
    if (error is ApiException && error.message.trim().isNotEmpty)
      return error.message;
    return fallback;
  }

  void _scheduleAdminLoginRedirect() {
    if (_redirectScheduled) return;
    _redirectScheduled = true;
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted) return;
      Navigator.pushNamedAndRemoveUntil(
          context, '/auth/admin/login', (route) => false);
    });
  }

  Future<void> _logout() async {
    await AppController.of(context).clearSession();
    if (!mounted) return;
    Navigator.pushNamedAndRemoveUntil(context, '/', (route) => false);
  }

  void _showActionError(String message) {
    if (!mounted) return;
    setState(() => _actionError = message);
    ScaffoldMessenger.of(context)
        .showSnackBar(SnackBar(content: Text(message)));
  }

  Future<bool> _confirm(
      {required String title,
      required String message,
      String confirmLabel = '确认'}) async {
    final result = await showDialog<bool>(
      context: context,
      builder: (dialogContext) => AlertDialog(
        title: Text(title),
        content: Text(message),
        actions: <Widget>[
          TextButton(
              onPressed: () => Navigator.pop(dialogContext, false),
              child: const Text('取消')),
          FilledButton(
            style: FilledButton.styleFrom(
                backgroundColor: Theme.of(dialogContext).colorScheme.error),
            onPressed: () => Navigator.pop(dialogContext, true),
            child: Text(confirmLabel),
          ),
        ],
      ),
    );
    return result == true;
  }

  Future<void> _deletePatient(AdminPatient patient) async {
    final confirmed = await _confirm(
      title: '删除患者档案？',
      message:
          '将删除「${patient.name.isEmpty ? '未命名患者' : patient.name}」及其档案。此操作不可撤销。',
      confirmLabel: '删除档案',
    );
    if (!confirmed || !mounted) return;
    setState(() => _actionBusy = true);
    try {
      await _api.deletePatient(patient.id);
      if (!mounted) return;
      _showActionError('患者档案已删除');
      await _loadPatients();
    } on Object catch (error) {
      _showActionError('删除患者失败：${_friendlyError(error, '请稍后重试')}');
    } finally {
      if (mounted) setState(() => _actionBusy = false);
    }
  }

  Future<void> _deleteDoctor(AdminDoctor doctor) async {
    final confirmed = await _confirm(
      title: '删除医生账号？',
      message:
          '将永久删除「${doctor.name.isEmpty ? '未命名医生' : doctor.name}」账号及关联信息。此操作不可撤销。',
      confirmLabel: '删除账号',
    );
    if (!confirmed || !mounted) return;
    setState(() => _actionBusy = true);
    try {
      await _api.deleteDoctor(doctor.id);
      if (!mounted) return;
      _showActionError('医生账号已删除');
      await _loadDoctors();
    } on Object catch (error) {
      _showActionError('删除医生失败：${_friendlyError(error, '请稍后重试')}');
    } finally {
      if (mounted) setState(() => _actionBusy = false);
    }
  }

  Future<void> _deleteMessage(AdminMessage message) async {
    final first = await _confirm(
      title: '物理删除留言？',
      message:
          '留言「${_shorten(message.content)}」将从数据库中永久删除，无法恢复。请确认你确实需要执行物理删除。',
      confirmLabel: '继续删除',
    );
    if (!first || !mounted) return;
    final second = await _confirm(
      title: '再次确认不可恢复操作',
      message: '这是第二次确认：删除留言 #${message.id} 后，患者和医生都无法再查看该记录。',
      confirmLabel: '确认永久删除',
    );
    if (!second || !mounted) return;
    setState(() => _actionBusy = true);
    try {
      await _api.deleteMessage(message.id);
      if (!mounted) return;
      _showActionError('留言已永久删除');
      await _loadMessages();
    } on Object catch (error) {
      _showActionError('删除留言失败：${_friendlyError(error, '请稍后重试')}');
    } finally {
      if (mounted) setState(() => _actionBusy = false);
    }
  }

  Future<void> _createPatient() async {
    final draft = await showDialog<AdminPatientDraft>(
        context: context, builder: (_) => const _PatientEditor());
    if (draft == null || !mounted) return;
    setState(() => _actionBusy = true);
    try {
      await _api.createPatient(draft.patient, draft.password!);
      if (!mounted) return;
      _showActionError('患者创建成功');
      await _loadPatients();
    } on Object catch (error) {
      _showActionError('创建患者失败：${_friendlyError(error, '请检查输入后重试')}');
    } finally {
      if (mounted) setState(() => _actionBusy = false);
    }
  }

  Future<void> _editPatient(AdminPatient patient) async {
    setState(() => _actionBusy = true);
    AdminPatient detail;
    try {
      detail = await _api.patientDetail(patient.id);
    } on Object catch (error) {
      if (mounted) setState(() => _actionBusy = false);
      _showActionError('获取患者详情失败：${_friendlyError(error, '请稍后重试')}');
      return;
    }
    if (!mounted) return;
    setState(() => _actionBusy = false);
    final draft = await showDialog<AdminPatientDraft>(
        context: context, builder: (_) => _PatientEditor(initial: detail));
    if (draft == null || !mounted) return;
    setState(() => _actionBusy = true);
    try {
      await _api.updatePatient(draft.patient, password: draft.password);
      if (!mounted) return;
      _showActionError('患者资料已更新');
      await _loadPatients();
    } on Object catch (error) {
      _showActionError('更新患者失败：${_friendlyError(error, '请检查输入后重试')}');
    } finally {
      if (mounted) setState(() => _actionBusy = false);
    }
  }

  Future<void> _viewPatient(AdminPatient patient) async {
    try {
      final detail = await _api.patientDetail(patient.id);
      if (!mounted) return;
      await showDialog<void>(
          context: context, builder: (_) => _PatientDetails(patient: detail));
    } on Object catch (error) {
      _showActionError('获取患者详情失败：${_friendlyError(error, '请稍后重试')}');
    }
  }

  Future<void> _createDoctor() async {
    final draft = await showDialog<AdminDoctorDraft>(
        context: context, builder: (_) => const _DoctorEditor());
    if (draft == null || !mounted) return;
    setState(() => _actionBusy = true);
    try {
      await _api.createDoctor(draft.doctor, draft.password!);
      if (!mounted) return;
      _showActionError('医生账号创建成功');
      await _loadDoctors();
    } on Object catch (error) {
      _showActionError('创建医生失败：${_friendlyError(error, '请检查输入后重试')}');
    } finally {
      if (mounted) setState(() => _actionBusy = false);
    }
  }

  Future<void> _editDoctor(AdminDoctor doctor) async {
    setState(() => _actionBusy = true);
    AdminDoctor detail;
    try {
      detail = await _api.doctorDetail(doctor.id);
    } on Object catch (error) {
      if (mounted) setState(() => _actionBusy = false);
      _showActionError('获取医生详情失败：${_friendlyError(error, '请稍后重试')}');
      return;
    }
    if (!mounted) return;
    setState(() => _actionBusy = false);
    final draft = await showDialog<AdminDoctorDraft>(
        context: context, builder: (_) => _DoctorEditor(initial: detail));
    if (draft == null || !mounted) return;
    if (detail.status && !draft.doctor.status) {
      final confirmed = await _confirm(
          title: '确认禁用医生？',
          message: '禁用后该医生将无法继续使用工作台或回复留言。',
          confirmLabel: '确认禁用');
      if (!confirmed || !mounted) return;
    }
    setState(() => _actionBusy = true);
    try {
      await _api.updateDoctor(draft.doctor, password: draft.password);
      if (!mounted) return;
      _showActionError(draft.doctor.status ? '医生资料已更新' : '医生已禁用');
      await _loadDoctors();
    } on Object catch (error) {
      _showActionError('更新医生失败：${_friendlyError(error, '请检查输入后重试')}');
    } finally {
      if (mounted) setState(() => _actionBusy = false);
    }
  }

  Future<void> _viewDoctor(AdminDoctor doctor) async {
    try {
      final detail = await _api.doctorDetail(doctor.id);
      if (!mounted) return;
      await showDialog<void>(
          context: context, builder: (_) => _DoctorDetails(doctor: detail));
    } on Object catch (error) {
      _showActionError('获取医生详情失败：${_friendlyError(error, '请稍后重试')}');
    }
  }

  Future<void> _viewMessage(AdminMessage message) async {
    try {
      final detail = await _api.messageDetail(message.id);
      if (!mounted) return;
      await showDialog<void>(
          context: context,
          builder: (_) => _MessageDetails(
              message: detail, onDelete: () => _deleteMessage(detail)));
    } on Object catch (error) {
      _showActionError('获取留言详情失败：${_friendlyError(error, '请稍后重试')}');
    }
  }

  @override
  Widget build(BuildContext context) {
    if (!_hasAdminAccess) {
      _scheduleAdminLoginRedirect();
      return const Scaffold(body: Center(child: CircularProgressIndicator()));
    }
    final compact = MediaQuery.sizeOf(context).width < 900;
    final titles = const <String>['管理总览', '患者管理', '医生管理', '留言中心', '系统日志'];
    return Scaffold(
      appBar: AppBar(
        title: Row(children: <Widget>[
          const Icon(Icons.health_and_safety_rounded, color: AppTheme.teal),
          const SizedBox(width: 10),
          Text(titles[_selected])
        ]),
        actions: <Widget>[
          if (_actionBusy)
            const Padding(
                padding: EdgeInsets.symmetric(horizontal: 14),
                child: Center(
                    child: SizedBox(
                        width: 18,
                        height: 18,
                        child: CircularProgressIndicator(strokeWidth: 2)))),
          if (!compact)
            Padding(
                padding: const EdgeInsets.only(right: 6),
                child: Text(
                    AppController.of(context).session?.displayName ?? '管理员')),
          IconButton(
              tooltip: '退出登录',
              onPressed: _logout,
              icon: const Icon(Icons.logout_rounded)),
        ],
      ),
      drawer: compact ? Drawer(child: _drawerContent(titles)) : null,
      body: SafeArea(
        child: Row(
          children: <Widget>[
            if (!compact) _rail(titles),
            Expanded(child: _content()),
          ],
        ),
      ),
      bottomNavigationBar: compact
          ? NavigationBar(
              selectedIndex: _selected,
              onDestinationSelected: _select,
              destinations: const <NavigationDestination>[
                NavigationDestination(
                    icon: Icon(Icons.dashboard_outlined),
                    selectedIcon: Icon(Icons.dashboard_rounded),
                    label: '总览'),
                NavigationDestination(
                    icon: Icon(Icons.people_outline),
                    selectedIcon: Icon(Icons.people_rounded),
                    label: '患者'),
                NavigationDestination(
                    icon: Icon(Icons.medical_services_outlined),
                    selectedIcon: Icon(Icons.medical_services_rounded),
                    label: '医生'),
                NavigationDestination(
                    icon: Icon(Icons.forum_outlined),
                    selectedIcon: Icon(Icons.forum_rounded),
                    label: '留言'),
                NavigationDestination(
                    icon: Icon(Icons.receipt_long_outlined),
                    selectedIcon: Icon(Icons.receipt_long_rounded),
                    label: '日志'),
              ],
            )
          : null,
    );
  }

  Widget _rail(List<String> titles) => NavigationRail(
        selectedIndex: _selected,
        onDestinationSelected: _select,
        extended: MediaQuery.sizeOf(context).width >= 1180,
        leading: Padding(
            padding: const EdgeInsets.only(bottom: 24),
            child: AppLogo(compact: MediaQuery.sizeOf(context).width < 1180)),
        labelType: MediaQuery.sizeOf(context).width >= 1180
            ? NavigationRailLabelType.none
            : NavigationRailLabelType.all,
        destinations: const <NavigationRailDestination>[
          NavigationRailDestination(
              icon: Icon(Icons.dashboard_outlined),
              selectedIcon: Icon(Icons.dashboard_rounded),
              label: Text('总览')),
          NavigationRailDestination(
              icon: Icon(Icons.people_outline),
              selectedIcon: Icon(Icons.people_rounded),
              label: Text('患者')),
          NavigationRailDestination(
              icon: Icon(Icons.medical_services_outlined),
              selectedIcon: Icon(Icons.medical_services_rounded),
              label: Text('医生')),
          NavigationRailDestination(
              icon: Icon(Icons.forum_outlined),
              selectedIcon: Icon(Icons.forum_rounded),
              label: Text('留言')),
          NavigationRailDestination(
              icon: Icon(Icons.receipt_long_outlined),
              selectedIcon: Icon(Icons.receipt_long_rounded),
              label: Text('日志')),
        ],
      );

  Widget _drawerContent(List<String> titles) => SafeArea(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: <Widget>[
            Padding(
                padding: const EdgeInsets.fromLTRB(22, 26, 22, 18),
                child: Row(children: <Widget>[
                  const Icon(Icons.health_and_safety_rounded,
                      color: AppTheme.teal, size: 30),
                  const SizedBox(width: 12),
                  Text('管理员工作台',
                      style: Theme.of(context)
                          .textTheme
                          .titleMedium
                          ?.copyWith(fontWeight: FontWeight.w800))
                ])),
            const Divider(height: 1),
            for (var i = 0; i < titles.length; i++)
              ListTile(
                selected: i == _selected,
                leading: Icon(<IconData>[
                  Icons.dashboard_rounded,
                  Icons.people_rounded,
                  Icons.medical_services_rounded,
                  Icons.forum_rounded,
                  Icons.receipt_long_rounded
                ][i]),
                title: Text(titles[i]),
                onTap: () {
                  Navigator.pop(context);
                  _select(i);
                },
              ),
            const Spacer(),
            ListTile(
                leading: const Icon(Icons.logout_rounded),
                title: const Text('退出登录'),
                onTap: _logout),
            const SizedBox(height: 10),
          ],
        ),
      );

  Widget _content() {
    final pages = <Widget>[
      _dashboard(),
      _patientsPage(),
      _doctorsPage(),
      _messagesPage(),
      _logsPage()
    ];
    return IndexedStack(index: _selected, children: pages);
  }

  Widget _pageBody(
          {required Widget child,
          required VoidCallback onRefresh,
          required bool loading,
          String? error}) =>
      LayoutBuilder(
        builder: (context, constraints) => RefreshIndicator(
          onRefresh: () async => onRefresh(),
          child: ListView(
            physics: const AlwaysScrollableScrollPhysics(),
            padding: EdgeInsets.fromLTRB(constraints.maxWidth < 600 ? 16 : 28,
                20, constraints.maxWidth < 600 ? 16 : 28, 34),
            children: <Widget>[
              if (_actionError != null) ...<Widget>[
                _InlineNotice(
                    message: _actionError!,
                    onClose: () => setState(() => _actionError = null)),
                const SizedBox(height: 12),
              ],
              if (loading && error == null)
                const Padding(
                    padding: EdgeInsets.symmetric(vertical: 120),
                    child: LoadingView(label: '正在加载管理员数据…'))
              else if (error != null)
                Padding(
                    padding: const EdgeInsets.symmetric(vertical: 90),
                    child: ErrorView(message: error, onRetry: onRefresh))
              else
                child,
            ],
          ),
        ),
      );

  Widget _dashboard() => _pageBody(
        onRefresh: _loadDashboard,
        loading: _dashboardLoading,
        error: _dashboardError,
        child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              SectionTitle(title: '管理总览', subtitle: '平台关键运营指标与最近活动'),
              const SizedBox(height: 20),
              LayoutBuilder(builder: (context, constraints) {
                final columns = constraints.maxWidth >= 1000
                    ? 4
                    : constraints.maxWidth >= 600
                        ? 2
                        : 1;
                return GridView.count(
                  crossAxisCount: columns,
                  crossAxisSpacing: 14,
                  mainAxisSpacing: 14,
                  childAspectRatio: columns == 1 ? 4.5 : 2.1,
                  shrinkWrap: true,
                  physics: const NeverScrollableScrollPhysics(),
                  children: <Widget>[
                    _StatCard(
                        label: '总患者数',
                        value: '${_stats?.totalPatients ?? 0}',
                        icon: Icons.people_rounded,
                        color: AppTheme.teal),
                    _StatCard(
                        label: '启用医生数',
                        value: '${_stats?.totalDoctors ?? 0}',
                        icon: Icons.medical_services_rounded,
                        color: const Color(0xff4c68a1)),
                    _StatCard(
                        label: '待回复留言',
                        value: '${_stats?.pendingMessages ?? 0}',
                        icon: Icons.mark_unread_chat_alt_rounded,
                        color: AppTheme.coral),
                    _StatCard(
                        label: '今日登录',
                        value: '${_stats?.todayLogins ?? 0}',
                        icon: Icons.login_rounded,
                        color: const Color(0xff8a5a35)),
                  ],
                );
              }),
              const SizedBox(height: 24),
              MedicalCard(
                child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: <Widget>[
                      Text('最近活动',
                          style: Theme.of(context)
                              .textTheme
                              .titleMedium
                              ?.copyWith(fontWeight: FontWeight.w800)),
                      const SizedBox(height: 6),
                      const Text('最近 10 条平台登录和操作记录',
                          style: TextStyle(color: Colors.black54)),
                      const SizedBox(height: 14),
                      if (_activities.isEmpty)
                        const EmptyState(
                            title: '暂无最近活动', icon: Icons.history_rounded)
                      else
                        ..._activities.map(
                            (activity) => _ActivityRow(activity: activity)),
                    ]),
              ),
            ]),
      );

  Widget _patientsPage() => _pageBody(
        onRefresh: _loadPatients,
        loading: _patientsLoading,
        error: _patientsError,
        child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              SectionTitle(
                title: '患者管理',
                subtitle: '搜索、查看和维护患者完整医疗档案',
                action: ElevatedButton.icon(
                    onPressed: _actionBusy ? null : _createPatient,
                    icon: const Icon(Icons.person_add_rounded),
                    label: const Text('新增患者')),
              ),
              const SizedBox(height: 18),
              _patientsToolbar(),
              const SizedBox(height: 14),
              if (_patients.isEmpty)
                const MedicalCard(
                    child: EmptyState(
                        title: '暂无患者数据', description: '调整筛选条件或新增一位患者'))
              else
                _PatientList(
                    patients: _patients,
                    onView: _viewPatient,
                    onEdit: _editPatient,
                    onDelete: _deletePatient),
            ]),
      );

  Widget _patientsToolbar() => MedicalCard(
        padding: const EdgeInsets.all(14),
        child: LayoutBuilder(builder: (context, constraints) {
          final compact = constraints.maxWidth < 620;
          final fields = <Widget>[
            TextField(
                controller: _patientSearch,
                textInputAction: TextInputAction.search,
                onSubmitted: (_) => _loadPatients(),
                decoration: const InputDecoration(
                    labelText: '姓名或手机号',
                    prefixIcon: Icon(Icons.search_rounded))),
            DropdownButtonFormField<String>(
                initialValue: _patientType,
                decoration: const InputDecoration(labelText: '血友病类型'),
                items: const <DropdownMenuItem<String>>[
                  DropdownMenuItem(value: '', child: Text('全部类型')),
                  DropdownMenuItem(value: 'A', child: Text('血友病 A')),
                  DropdownMenuItem(value: 'B', child: Text('血友病 B')),
                  DropdownMenuItem(value: 'VWD', child: Text('VWD'))
                ],
                onChanged: (value) =>
                    setState(() => _patientType = value ?? '')),
            TextField(
                controller: _patientProvince,
                textInputAction: TextInputAction.search,
                onSubmitted: (_) => _loadPatients(),
                decoration: const InputDecoration(
                    labelText: '省份',
                    prefixIcon: Icon(Icons.location_on_outlined))),
          ];
          return compact
              ? Column(children: <Widget>[
                  for (final field in fields)
                    Padding(
                        padding: const EdgeInsets.only(bottom: 10),
                        child: field),
                  SizedBox(
                      width: double.infinity,
                      child: FilledButton.icon(
                          onPressed: _loadPatients,
                          icon: const Icon(Icons.filter_alt_rounded),
                          label: const Text('应用筛选')))
                ])
              : Row(children: <Widget>[
                  for (final field in fields)
                    Expanded(
                        child: Padding(
                            padding: const EdgeInsets.only(right: 10),
                            child: field)),
                  FilledButton.icon(
                      onPressed: _loadPatients,
                      icon: const Icon(Icons.filter_alt_rounded),
                      label: const Text('筛选'))
                ]);
        }),
      );

  Widget _doctorsPage() => _pageBody(
        onRefresh: _loadDoctors,
        loading: _doctorsLoading,
        error: _doctorsError,
        child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              SectionTitle(
                title: '医生管理',
                subtitle: '维护医生账号、机构信息和启用状态',
                action: ElevatedButton.icon(
                    onPressed: _actionBusy ? null : _createDoctor,
                    icon: const Icon(Icons.person_add_rounded),
                    label: const Text('新增医生')),
              ),
              const SizedBox(height: 18),
              _doctorsToolbar(),
              const SizedBox(height: 14),
              if (_doctors.isEmpty)
                const MedicalCard(
                    child: EmptyState(
                        title: '暂无医生数据', description: '调整筛选条件或新增一位医生'))
              else
                _DoctorList(
                    doctors: _doctors,
                    onView: _viewDoctor,
                    onEdit: _editDoctor,
                    onDelete: _deleteDoctor),
            ]),
      );

  Widget _doctorsToolbar() => MedicalCard(
        padding: const EdgeInsets.all(14),
        child: LayoutBuilder(builder: (context, constraints) {
          final compact = constraints.maxWidth < 620;
          final fields = <Widget>[
            TextField(
                controller: _doctorSearch,
                textInputAction: TextInputAction.search,
                onSubmitted: (_) => _loadDoctors(),
                decoration: const InputDecoration(
                    labelText: '姓名或手机号',
                    prefixIcon: Icon(Icons.search_rounded))),
            TextField(
                controller: _doctorHospital,
                textInputAction: TextInputAction.search,
                onSubmitted: (_) => _loadDoctors(),
                decoration: const InputDecoration(
                    labelText: '医院',
                    prefixIcon: Icon(Icons.local_hospital_outlined))),
          ];
          return compact
              ? Column(children: <Widget>[
                  for (final field in fields)
                    Padding(
                        padding: const EdgeInsets.only(bottom: 10),
                        child: field),
                  SizedBox(
                      width: double.infinity,
                      child: FilledButton.icon(
                          onPressed: _loadDoctors,
                          icon: const Icon(Icons.filter_alt_rounded),
                          label: const Text('应用筛选')))
                ])
              : Row(children: <Widget>[
                  for (final field in fields)
                    Expanded(
                        child: Padding(
                            padding: const EdgeInsets.only(right: 10),
                            child: field)),
                  FilledButton.icon(
                      onPressed: _loadDoctors,
                      icon: const Icon(Icons.filter_alt_rounded),
                      label: const Text('筛选'))
                ]);
        }),
      );

  Widget _messagesPage() => _pageBody(
        onRefresh: _loadMessages,
        loading: _messagesLoading,
        error: _messagesError,
        child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              SectionTitle(title: '留言中心', subtitle: '查看患者留言及医生回复；管理员端不提供代回复功能'),
              const SizedBox(height: 18),
              _messagesToolbar(),
              const SizedBox(height: 14),
              if (_messages.isEmpty)
                const MedicalCard(
                    child: EmptyState(
                        title: '暂无留言',
                        description: '当前筛选条件下没有留言记录',
                        icon: Icons.forum_outlined))
              else
                _MessageList(
                    messages: _messages,
                    onView: _viewMessage,
                    onDelete: _deleteMessage),
            ]),
      );

  Widget _messagesToolbar() => MedicalCard(
        padding: const EdgeInsets.all(14),
        child: LayoutBuilder(builder: (context, constraints) {
          final compact = constraints.maxWidth < 620;
          final fields = <Widget>[
            TextField(
                controller: _messageDepartment,
                textInputAction: TextInputAction.search,
                onSubmitted: (_) => _loadMessages(),
                decoration: const InputDecoration(
                    labelText: '咨询科室',
                    prefixIcon: Icon(Icons.local_hospital_outlined))),
            DropdownButtonFormField<String>(
                initialValue: _messageStatus,
                decoration: const InputDecoration(labelText: '留言状态'),
                items: const <DropdownMenuItem<String>>[
                  DropdownMenuItem(value: '', child: Text('全部状态')),
                  DropdownMenuItem(value: 'pending', child: Text('待回复')),
                  DropdownMenuItem(value: 'replied', child: Text('已回复'))
                ],
                onChanged: (value) =>
                    setState(() => _messageStatus = value ?? '')),
          ];
          return compact
              ? Column(children: <Widget>[
                  for (final field in fields)
                    Padding(
                        padding: const EdgeInsets.only(bottom: 10),
                        child: field),
                  SizedBox(
                      width: double.infinity,
                      child: FilledButton.icon(
                          onPressed: _loadMessages,
                          icon: const Icon(Icons.filter_alt_rounded),
                          label: const Text('应用筛选')))
                ])
              : Row(children: <Widget>[
                  for (final field in fields)
                    Expanded(
                        child: Padding(
                            padding: const EdgeInsets.only(right: 10),
                            child: field)),
                  FilledButton.icon(
                      onPressed: _loadMessages,
                      icon: const Icon(Icons.filter_alt_rounded),
                      label: const Text('筛选'))
                ]);
        }),
      );

  Widget _logsPage() => _pageBody(
        onRefresh: _loadLogs,
        loading: _logsLoading,
        error: _logsError,
        child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              SectionTitle(title: '系统日志', subtitle: '登录审计记录，服务端最多返回最近 100 条'),
              const SizedBox(height: 18),
              _logsToolbar(),
              const SizedBox(height: 14),
              if (_logs.isEmpty)
                const MedicalCard(
                    child: EmptyState(
                        title: '暂无日志',
                        description: '当前筛选条件下没有登录记录',
                        icon: Icons.receipt_long_outlined))
              else
                _LogList(logs: _logs),
            ]),
      );

  Widget _logsToolbar() => MedicalCard(
        padding: const EdgeInsets.all(14),
        child: LayoutBuilder(builder: (context, constraints) {
          final compact = constraints.maxWidth < 700;
          final fields = <Widget>[
            DropdownButtonFormField<String>(
                initialValue: _logUserType,
                decoration: const InputDecoration(labelText: '用户类型'),
                items: const <DropdownMenuItem<String>>[
                  DropdownMenuItem(value: '', child: Text('全部用户')),
                  DropdownMenuItem(value: 'patient', child: Text('患者')),
                  DropdownMenuItem(value: 'doctor', child: Text('医生')),
                  DropdownMenuItem(value: 'admin', child: Text('管理员')),
                  DropdownMenuItem(value: 'super_admin', child: Text('超级管理员'))
                ],
                onChanged: (value) =>
                    setState(() => _logUserType = value ?? '')),
            _DateInput(controller: _logFrom, label: '开始日期'),
            _DateInput(controller: _logTo, label: '结束日期'),
          ];
          return compact
              ? Column(children: <Widget>[
                  for (final field in fields)
                    Padding(
                        padding: const EdgeInsets.only(bottom: 10),
                        child: field),
                  SizedBox(
                      width: double.infinity,
                      child: FilledButton.icon(
                          onPressed: _loadLogs,
                          icon: const Icon(Icons.filter_alt_rounded),
                          label: const Text('应用筛选')))
                ])
              : Row(children: <Widget>[
                  for (final field in fields)
                    Expanded(
                        child: Padding(
                            padding: const EdgeInsets.only(right: 10),
                            child: field)),
                  FilledButton.icon(
                      onPressed: _loadLogs,
                      icon: const Icon(Icons.filter_alt_rounded),
                      label: const Text('筛选'))
                ]);
        }),
      );

  String _shorten(String value) {
    final normalized = value.replaceAll(RegExp(r'\s+'), ' ').trim();
    return normalized.length > 24
        ? '${normalized.substring(0, 24)}…'
        : normalized.isEmpty
            ? '无文字内容'
            : normalized;
  }
}

class _InlineNotice extends StatelessWidget {
  const _InlineNotice({required this.message, required this.onClose});
  final String message;
  final VoidCallback onClose;

  @override
  Widget build(BuildContext context) => Material(
        color: Theme.of(context).colorScheme.primaryContainer,
        borderRadius: BorderRadius.circular(14),
        child: ListTile(
            leading: const Icon(Icons.info_outline_rounded),
            title: Text(message),
            trailing: IconButton(
                onPressed: onClose, icon: const Icon(Icons.close_rounded))),
      );
}

class _StatCard extends StatelessWidget {
  const _StatCard(
      {required this.label,
      required this.value,
      required this.icon,
      required this.color});
  final String label;
  final String value;
  final IconData icon;
  final Color color;

  @override
  Widget build(BuildContext context) => MedicalCard(
        padding: const EdgeInsets.all(18),
        child: Row(children: <Widget>[
          Container(
              width: 48,
              height: 48,
              decoration: BoxDecoration(
                  color: color.withAlpha(24),
                  borderRadius: BorderRadius.circular(15)),
              child: Icon(icon, color: color)),
          const SizedBox(width: 14),
          Expanded(
              child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  mainAxisAlignment: MainAxisAlignment.center,
                  children: <Widget>[
                Text(label, style: const TextStyle(color: Colors.black54)),
                const SizedBox(height: 3),
                Text(value,
                    style: Theme.of(context)
                        .textTheme
                        .headlineSmall
                        ?.copyWith(fontWeight: FontWeight.w900, color: color))
              ])),
        ]),
      );
}

class _ActivityRow extends StatelessWidget {
  const _ActivityRow({required this.activity});
  final AdminActivity activity;

  @override
  Widget build(BuildContext context) => ListTile(
        contentPadding: EdgeInsets.zero,
        leading: CircleAvatar(
            backgroundColor: AppTheme.mint,
            foregroundColor: AppTheme.teal,
            child: const Icon(Icons.person_outline_rounded)),
        title: Text(activity.user.isEmpty ? '未知用户' : activity.user,
            style: const TextStyle(fontWeight: FontWeight.w700)),
        subtitle: Text(
            '${activity.action.isEmpty ? '系统活动' : activity.action} · ${_formatDate(activity.time)}'),
        trailing: StatusChip(
            label: activity.status == 'success'
                ? '成功'
                : activity.status.isEmpty
                    ? '记录'
                    : activity.status,
            color:
                activity.status == 'success' ? Colors.green : Colors.blueGrey),
      );
}

class _PatientList extends StatelessWidget {
  const _PatientList(
      {required this.patients,
      required this.onView,
      required this.onEdit,
      required this.onDelete});
  final List<AdminPatient> patients;
  final ValueChanged<AdminPatient> onView;
  final ValueChanged<AdminPatient> onEdit;
  final ValueChanged<AdminPatient> onDelete;

  @override
  Widget build(BuildContext context) => LayoutBuilder(
      builder: (context, constraints) => constraints.maxWidth < 720
          ? Column(
              children: patients
                  .map((patient) => Padding(
                      padding: const EdgeInsets.only(bottom: 10),
                      child: _PatientCard(
                          patient: patient,
                          onView: onView,
                          onEdit: onEdit,
                          onDelete: onDelete)))
                  .toList())
          : MedicalCard(
              padding: EdgeInsets.zero,
              child: SingleChildScrollView(
                  scrollDirection: Axis.horizontal,
                  child: DataTable(
                      columns: const <DataColumn>[
                        DataColumn(label: Text('患者')),
                        DataColumn(label: Text('类型')),
                        DataColumn(label: Text('地区')),
                        DataColumn(label: Text('体重')),
                        DataColumn(label: Text('注册时间')),
                        DataColumn(label: Text('操作'))
                      ],
                      rows: patients
                          .map((patient) => DataRow(cells: <DataCell>[
                                _dataCell(
                                    '${patient.name.isEmpty ? '未命名' : patient.name}\n${patient.phone}'),
                                DataCell(
                                    StatusChip(label: patient.hemophiliaType)),
                                _dataCell('${patient.province} ${patient.city}'
                                        .trim()
                                        .isEmpty
                                    ? '-'
                                    : '${patient.province} ${patient.city}'),
                                _dataCell(patient.weight == null
                                    ? '-'
                                    : '${patient.weight} kg'),
                                _dataCell(
                                    _formatDate(patient.registrationDate)),
                                DataCell(_RowActions(
                                    onView: () => onView(patient),
                                    onEdit: () => onEdit(patient),
                                    onDelete: () => onDelete(patient)))
                              ]))
                          .toList()))));
}

class _PatientCard extends StatelessWidget {
  const _PatientCard(
      {required this.patient,
      required this.onView,
      required this.onEdit,
      required this.onDelete});
  final AdminPatient patient;
  final ValueChanged<AdminPatient> onView;
  final ValueChanged<AdminPatient> onEdit;
  final ValueChanged<AdminPatient> onDelete;

  @override
  Widget build(BuildContext context) => MedicalCard(
          child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
            Row(children: <Widget>[
              CircleAvatar(
                  backgroundColor: AppTheme.mint,
                  foregroundColor: AppTheme.teal,
                  child: const Icon(Icons.person_rounded)),
              const SizedBox(width: 12),
              Expanded(
                  child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: <Widget>[
                    Text(patient.name.isEmpty ? '未命名患者' : patient.name,
                        style: const TextStyle(fontWeight: FontWeight.w800)),
                    Text(patient.phone.isEmpty ? '未填写手机号' : patient.phone,
                        style: const TextStyle(color: Colors.black54))
                  ])),
              StatusChip(label: patient.hemophiliaType)
            ]),
            const Divider(height: 24),
            Wrap(spacing: 22, runSpacing: 8, children: <Widget>[
              _InfoPair(
                  '地区',
                  '${patient.province} ${patient.city}'.trim().isEmpty
                      ? '-'
                      : '${patient.province} ${patient.city}'),
              _InfoPair('年龄', patient.age == null ? '-' : '${patient.age} 岁'),
              _InfoPair(
                  '体重', patient.weight == null ? '-' : '${patient.weight} kg'),
              _InfoPair(
                  '基础活性',
                  patient.baselineActivity == null
                      ? '-'
                      : '${patient.baselineActivity}')
            ]),
            const SizedBox(height: 12),
            Align(
                alignment: Alignment.centerRight,
                child: _RowActions(
                    onView: () => onView(patient),
                    onEdit: () => onEdit(patient),
                    onDelete: () => onDelete(patient))),
          ]));
}

class _DoctorList extends StatelessWidget {
  const _DoctorList(
      {required this.doctors,
      required this.onView,
      required this.onEdit,
      required this.onDelete});
  final List<AdminDoctor> doctors;
  final ValueChanged<AdminDoctor> onView;
  final ValueChanged<AdminDoctor> onEdit;
  final ValueChanged<AdminDoctor> onDelete;

  @override
  Widget build(BuildContext context) => LayoutBuilder(
      builder: (context, constraints) => constraints.maxWidth < 720
          ? Column(
              children: doctors
                  .map((doctor) => Padding(
                      padding: const EdgeInsets.only(bottom: 10),
                      child: _DoctorCard(
                          doctor: doctor,
                          onView: onView,
                          onEdit: onEdit,
                          onDelete: onDelete)))
                  .toList())
          : MedicalCard(
              padding: EdgeInsets.zero,
              child: SingleChildScrollView(
                  scrollDirection: Axis.horizontal,
                  child: DataTable(
                      columns: const <DataColumn>[
                        DataColumn(label: Text('医生')),
                        DataColumn(label: Text('医院 / 科室')),
                        DataColumn(label: Text('状态')),
                        DataColumn(label: Text('创建时间')),
                        DataColumn(label: Text('操作'))
                      ],
                      rows: doctors
                          .map((doctor) => DataRow(cells: <DataCell>[
                                _dataCell(
                                    '${doctor.name.isEmpty ? '未命名' : doctor.name}\n${doctor.phone}'),
                                _dataCell(
                                    '${doctor.hospital}\n${doctor.department}'),
                                DataCell(StatusChip(
                                    label: doctor.status ? '启用' : '禁用',
                                    color: doctor.status
                                        ? Colors.green
                                        : Colors.grey)),
                                _dataCell(_formatDate(doctor.createdAt)),
                                DataCell(_RowActions(
                                    onView: () => onView(doctor),
                                    onEdit: () => onEdit(doctor),
                                    onDelete: () => onDelete(doctor)))
                              ]))
                          .toList()))));
}

class _DoctorCard extends StatelessWidget {
  const _DoctorCard(
      {required this.doctor,
      required this.onView,
      required this.onEdit,
      required this.onDelete});
  final AdminDoctor doctor;
  final ValueChanged<AdminDoctor> onView;
  final ValueChanged<AdminDoctor> onEdit;
  final ValueChanged<AdminDoctor> onDelete;

  @override
  Widget build(BuildContext context) => MedicalCard(
          child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
            Row(children: <Widget>[
              CircleAvatar(
                  backgroundColor: const Color(0xffe8edf8),
                  foregroundColor: const Color(0xff4c68a1),
                  child: const Icon(Icons.medical_services_rounded)),
              const SizedBox(width: 12),
              Expanded(
                  child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: <Widget>[
                    Text(doctor.name.isEmpty ? '未命名医生' : doctor.name,
                        style: const TextStyle(fontWeight: FontWeight.w800)),
                    Text(doctor.phone.isEmpty ? '未填写手机号' : doctor.phone,
                        style: const TextStyle(color: Colors.black54))
                  ])),
              StatusChip(
                  label: doctor.status ? '启用' : '禁用',
                  color: doctor.status ? Colors.green : Colors.grey)
            ]),
            const Divider(height: 24),
            Wrap(spacing: 22, runSpacing: 8, children: <Widget>[
              _InfoPair('医院', doctor.hospital.isEmpty ? '-' : doctor.hospital),
              _InfoPair(
                  '科室', doctor.department.isEmpty ? '-' : doctor.department)
            ]),
            const SizedBox(height: 12),
            Align(
                alignment: Alignment.centerRight,
                child: _RowActions(
                    onView: () => onView(doctor),
                    onEdit: () => onEdit(doctor),
                    onDelete: () => onDelete(doctor))),
          ]));
}

class _MessageList extends StatelessWidget {
  const _MessageList(
      {required this.messages, required this.onView, required this.onDelete});
  final List<AdminMessage> messages;
  final ValueChanged<AdminMessage> onView;
  final ValueChanged<AdminMessage> onDelete;

  @override
  Widget build(BuildContext context) => LayoutBuilder(
      builder: (context, constraints) => constraints.maxWidth < 720
          ? Column(
              children: messages
                  .map((message) => Padding(
                      padding: const EdgeInsets.only(bottom: 10),
                      child: _MessageCard(
                          message: message,
                          onView: onView,
                          onDelete: onDelete)))
                  .toList())
          : MedicalCard(
              padding: EdgeInsets.zero,
              child: SingleChildScrollView(
                  scrollDirection: Axis.horizontal,
                  child: DataTable(
                      columns: const <DataColumn>[
                        DataColumn(label: Text('患者')),
                        DataColumn(label: Text('科室')),
                        DataColumn(label: Text('留言内容')),
                        DataColumn(label: Text('状态')),
                        DataColumn(label: Text('时间')),
                        DataColumn(label: Text('操作'))
                      ],
                      rows: messages
                          .map((message) => DataRow(cells: <DataCell>[
                                _dataCell(
                                    '${message.patientName.isEmpty ? '访客' : message.patientName}\n${message.phone}'),
                                _dataCell(message.department.isEmpty
                                    ? '-'
                                    : message.department),
                                _dataCell(
                                    message.content.isEmpty
                                        ? '-'
                                        : message.content,
                                    maxLines: 2),
                                DataCell(StatusChip(
                                    label: _messageStatusLabel(message.status),
                                    color: message.status == 'replied'
                                        ? Colors.green
                                        : AppTheme.coral)),
                                _dataCell(_formatDate(message.createdAt)),
                                DataCell(_RowActions(
                                    onView: () => onView(message),
                                    onDelete: () => onDelete(message),
                                    canEdit: false))
                              ]))
                          .toList()))));
}

class _MessageCard extends StatelessWidget {
  const _MessageCard(
      {required this.message, required this.onView, required this.onDelete});
  final AdminMessage message;
  final ValueChanged<AdminMessage> onView;
  final ValueChanged<AdminMessage> onDelete;

  @override
  Widget build(BuildContext context) => MedicalCard(
          child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
            Row(children: <Widget>[
              CircleAvatar(
                  backgroundColor: const Color(0xffffeee9),
                  foregroundColor: AppTheme.coral,
                  child: const Icon(Icons.chat_bubble_outline_rounded)),
              const SizedBox(width: 12),
              Expanded(
                  child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: <Widget>[
                    Text(
                        message.patientName.isEmpty
                            ? '访客'
                            : message.patientName,
                        style: const TextStyle(fontWeight: FontWeight.w800)),
                    Text(
                        '${message.department.isEmpty ? '未指定科室' : message.department} · ${_formatDate(message.createdAt)}',
                        style: const TextStyle(color: Colors.black54))
                  ])),
              StatusChip(
                  label: _messageStatusLabel(message.status),
                  color: message.status == 'replied'
                      ? Colors.green
                      : AppTheme.coral)
            ]),
            const SizedBox(height: 14),
            Text(message.content.isEmpty ? '（无文字内容）' : message.content,
                maxLines: 3, overflow: TextOverflow.ellipsis),
            if (message.replyContent.isNotEmpty) ...<Widget>[
              const SizedBox(height: 8),
              Text('医生回复：${message.replyContent}',
                  maxLines: 2,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(color: Colors.black54))
            ],
            const SizedBox(height: 10),
            Align(
                alignment: Alignment.centerRight,
                child: _RowActions(
                    onView: () => onView(message),
                    onDelete: () => onDelete(message),
                    canEdit: false)),
          ]));
}

class _LogList extends StatelessWidget {
  const _LogList({required this.logs});
  final List<AdminLog> logs;

  @override
  Widget build(BuildContext context) => LayoutBuilder(
      builder: (context, constraints) => constraints.maxWidth < 720
          ? Column(
              children: logs
                  .map((log) => Padding(
                      padding: const EdgeInsets.only(bottom: 10),
                      child: MedicalCard(
                          child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: <Widget>[
                            Row(children: <Widget>[
                              Icon(
                                  log.status == 'success'
                                      ? Icons.check_circle_outline_rounded
                                      : Icons.error_outline_rounded,
                                  color: log.status == 'success'
                                      ? Colors.green
                                      : Colors.redAccent),
                              const SizedBox(width: 10),
                              Expanded(
                                  child: Text(
                                      log.userName.isEmpty
                                          ? '用户 ID ${log.userId}'
                                          : log.userName,
                                      style: const TextStyle(
                                          fontWeight: FontWeight.w800))),
                              StatusChip(
                                  label: log.status == 'success'
                                      ? '成功'
                                      : log.status.isEmpty
                                          ? '-'
                                          : log.status,
                                  color: log.status == 'success'
                                      ? Colors.green
                                      : Colors.redAccent)
                            ]),
                            const SizedBox(height: 10),
                            Wrap(spacing: 18, runSpacing: 6, children: <Widget>[
                              _InfoPair('用户类型', _logTypeLabel(log.userType)),
                              _InfoPair('时间', _formatDate(log.loginTime)),
                              _InfoPair('IP',
                                  log.ipAddress.isEmpty ? '-' : log.ipAddress)
                            ]),
                            if (log.userAgent.isNotEmpty) ...<Widget>[
                              const SizedBox(height: 7),
                              Text(log.userAgent,
                                  maxLines: 2,
                                  overflow: TextOverflow.ellipsis,
                                  style: const TextStyle(
                                      color: Colors.black54, fontSize: 12))
                            ]
                          ]))))
                  .toList())
          : MedicalCard(
              padding: EdgeInsets.zero,
              child: SingleChildScrollView(
                  scrollDirection: Axis.horizontal,
                  child: DataTable(
                      columns: const <DataColumn>[
                        DataColumn(label: Text('用户')),
                        DataColumn(label: Text('类型')),
                        DataColumn(label: Text('IP 地址')),
                        DataColumn(label: Text('User-Agent')),
                        DataColumn(label: Text('登录时间')),
                        DataColumn(label: Text('状态'))
                      ],
                      rows: logs
                          .map((log) => DataRow(cells: <DataCell>[
                                _dataCell(log.userName.isEmpty
                                    ? 'ID:${log.userId}'
                                    : log.userName),
                                _dataCell(_logTypeLabel(log.userType)),
                                _dataCell(log.ipAddress.isEmpty
                                    ? '-'
                                    : log.ipAddress),
                                _dataCell(
                                    log.userAgent.isEmpty ? '-' : log.userAgent,
                                    maxLines: 1),
                                _dataCell(_formatDate(log.loginTime)),
                                DataCell(StatusChip(
                                    label: log.status == 'success'
                                        ? '成功'
                                        : log.status.isEmpty
                                            ? '-'
                                            : log.status,
                                    color: log.status == 'success'
                                        ? Colors.green
                                        : Colors.redAccent))
                              ]))
                          .toList()))));
}

class _RowActions extends StatelessWidget {
  const _RowActions(
      {required this.onView,
      this.onEdit,
      required this.onDelete,
      this.canEdit = true});
  final VoidCallback onView;
  final VoidCallback? onEdit;
  final VoidCallback onDelete;
  final bool canEdit;

  @override
  Widget build(BuildContext context) => Wrap(spacing: 2, children: <Widget>[
        IconButton(
            tooltip: '查看详情',
            onPressed: onView,
            icon: const Icon(Icons.visibility_outlined, size: 20)),
        if (canEdit && onEdit != null)
          IconButton(
              tooltip: '编辑',
              onPressed: onEdit,
              icon: const Icon(Icons.edit_outlined, size: 20)),
        IconButton(
            tooltip: '删除',
            onPressed: onDelete,
            color: Theme.of(context).colorScheme.error,
            icon: const Icon(Icons.delete_outline_rounded, size: 20)),
      ]);
}

class _InfoPair extends StatelessWidget {
  const _InfoPair(this.label, this.value);
  final String label;
  final String value;

  @override
  Widget build(BuildContext context) => RichText(
          text: TextSpan(
              style: DefaultTextStyle.of(context).style,
              children: <InlineSpan>[
            TextSpan(
                text: '$label：', style: const TextStyle(color: Colors.black54)),
            TextSpan(
                text: value,
                style: const TextStyle(fontWeight: FontWeight.w600))
          ]));
}

class _DateInput extends StatelessWidget {
  const _DateInput({required this.controller, required this.label});
  final TextEditingController controller;
  final String label;

  @override
  Widget build(BuildContext context) => TextField(
      controller: controller,
      readOnly: true,
      decoration: InputDecoration(
          labelText: label,
          prefixIcon: const Icon(Icons.calendar_today_outlined),
          suffixIcon: IconButton(
              icon: const Icon(Icons.edit_calendar_outlined),
              onPressed: () async {
                final now = DateTime.now();
                final picked = await showDatePicker(
                    context: context,
                    firstDate: DateTime(2000),
                    lastDate: DateTime(now.year + 1),
                    initialDate: _parseDate(controller.text) ?? now);
                if (picked != null) controller.text = _dateOnly(picked);
              })));
}

class _PatientDetails extends StatelessWidget {
  const _PatientDetails({required this.patient});
  final AdminPatient patient;

  @override
  Widget build(BuildContext context) => AlertDialog(
        title: Text('患者详情 #${patient.id}'),
        content: SizedBox(
            width: 620,
            child: SingleChildScrollView(
                child: Wrap(spacing: 28, runSpacing: 18, children: <Widget>[
              _InfoPair('姓名', patient.name.isEmpty ? '-' : patient.name),
              _InfoPair('手机号', patient.phone.isEmpty ? '-' : patient.phone),
              _InfoPair('性别', _genderLabel(patient.gender)),
              _InfoPair('年龄', patient.age == null ? '-' : '${patient.age} 岁'),
              _InfoPair('类型', patient.hemophiliaType),
              _InfoPair(
                  '省份', patient.province.isEmpty ? '-' : patient.province),
              _InfoPair('城市', patient.city.isEmpty ? '-' : patient.city),
              _InfoPair(
                  '体重', patient.weight == null ? '-' : '${patient.weight} kg'),
              _InfoPair(
                  '基础活性',
                  patient.baselineActivity == null
                      ? '-'
                      : '${patient.baselineActivity}'),
              _InfoPair('半衰期',
                  patient.halfLife == null ? '-' : '${patient.halfLife} h'),
              _InfoPair(
                  '回收率',
                  patient.recoveryRate == null
                      ? '-'
                      : '${patient.recoveryRate}'),
              _InfoPair('抑制物', patient.inhibitor ? '有' : '无'),
              _InfoPair('注册时间', _formatDate(patient.registrationDate))
            ]))),
        actions: <Widget>[
          TextButton(
              onPressed: () => Navigator.pop(context), child: const Text('关闭'))
        ],
      );
}

class _DoctorDetails extends StatelessWidget {
  const _DoctorDetails({required this.doctor});
  final AdminDoctor doctor;

  @override
  Widget build(BuildContext context) => AlertDialog(
          title: Text('医生详情 #${doctor.id}'),
          content: SizedBox(
              width: 520,
              child: Wrap(spacing: 28, runSpacing: 18, children: <Widget>[
                _InfoPair('姓名', doctor.name.isEmpty ? '-' : doctor.name),
                _InfoPair('手机号', doctor.phone.isEmpty ? '-' : doctor.phone),
                _InfoPair(
                    '医院', doctor.hospital.isEmpty ? '-' : doctor.hospital),
                _InfoPair(
                    '科室', doctor.department.isEmpty ? '-' : doctor.department),
                _InfoPair('状态', doctor.status ? '启用' : '禁用'),
                _InfoPair('创建时间', _formatDate(doctor.createdAt))
              ])),
          actions: <Widget>[
            TextButton(
                onPressed: () => Navigator.pop(context),
                child: const Text('关闭'))
          ]);
}

class _MessageDetails extends StatelessWidget {
  const _MessageDetails({required this.message, required this.onDelete});
  final AdminMessage message;
  final VoidCallback onDelete;

  @override
  Widget build(BuildContext context) => AlertDialog(
        title: Row(children: <Widget>[
          Expanded(child: Text('留言详情 #${message.id}')),
          StatusChip(
              label: _messageStatusLabel(message.status),
              color:
                  message.status == 'replied' ? Colors.green : AppTheme.coral)
        ]),
        content: SizedBox(
            width: 700,
            child: SingleChildScrollView(
                child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: <Widget>[
                  Wrap(spacing: 25, runSpacing: 14, children: <Widget>[
                    _InfoPair(
                        '患者',
                        message.patientName.isEmpty
                            ? '访客'
                            : message.patientName),
                    _InfoPair(
                        '联系电话', message.phone.isEmpty ? '-' : message.phone),
                    _InfoPair(
                        '年龄', message.age == null ? '-' : '${message.age} 岁'),
                    _InfoPair(
                        '地区',
                        '${message.province} ${message.city}'.trim().isEmpty
                            ? '-'
                            : '${message.province} ${message.city}'),
                    _InfoPair('科室',
                        message.department.isEmpty ? '-' : message.department),
                    _InfoPair(
                        '医保类型',
                        message.medicalInsuranceType.isEmpty
                            ? '-'
                            : message.medicalInsuranceType),
                    _InfoPair('留言时间', _formatDate(message.createdAt))
                  ]),
                  const SizedBox(height: 18),
                  const Text('留言内容',
                      style: TextStyle(fontWeight: FontWeight.w800)),
                  const SizedBox(height: 8),
                  Container(
                      width: double.infinity,
                      padding: const EdgeInsets.all(14),
                      decoration: BoxDecoration(
                          color: const Color(0xfff5f8f7),
                          borderRadius: BorderRadius.circular(12)),
                      child: SelectableText(message.content.isEmpty
                          ? '（无文字内容）'
                          : message.content)),
                  if (message.images.isNotEmpty) ...<Widget>[
                    const SizedBox(height: 18),
                    const Text('附件图片',
                        style: TextStyle(fontWeight: FontWeight.w800)),
                    const SizedBox(height: 8),
                    Wrap(
                        spacing: 10,
                        runSpacing: 10,
                        children: message.images
                            .map((url) => _MessageImage(url: url))
                            .toList()),
                  ],
                  if (message.replyContent.isNotEmpty) ...<Widget>[
                    const SizedBox(height: 18),
                    const Text('医生回复',
                        style: TextStyle(fontWeight: FontWeight.w800)),
                    const SizedBox(height: 8),
                    Container(
                        width: double.infinity,
                        padding: const EdgeInsets.all(14),
                        decoration: BoxDecoration(
                            color: const Color(0xffeaf6f2),
                            borderRadius: BorderRadius.circular(12)),
                        child: Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: <Widget>[
                              Text(message.replyContent),
                              const SizedBox(height: 6),
                              Text(
                                  '${message.doctorName.isEmpty ? '医生' : message.doctorName} · ${_formatDate(message.replyTime)}',
                                  style: const TextStyle(
                                      color: Colors.black54, fontSize: 12))
                            ])),
                  ],
                ]))),
        actions: <Widget>[
          TextButton(
              onPressed: () => Navigator.pop(context), child: const Text('关闭')),
          FilledButton.tonalIcon(
              onPressed: () {
                Navigator.pop(context);
                onDelete();
              },
              icon: const Icon(Icons.delete_outline_rounded),
              label: const Text('永久删除')),
        ],
      );
}

class _MessageImage extends StatelessWidget {
  const _MessageImage({required this.url});
  final String url;

  @override
  Widget build(BuildContext context) => ClipRRect(
      borderRadius: BorderRadius.circular(10),
      child: Image.network(url,
          width: 110,
          height: 90,
          fit: BoxFit.cover,
          errorBuilder: (_, __, ___) => Container(
              width: 110,
              height: 90,
              color: Colors.black12,
              alignment: Alignment.center,
              child: const Icon(Icons.broken_image_outlined))));
}

class AdminPatientDraft {
  const AdminPatientDraft({required this.patient, this.password});
  final AdminPatient patient;
  final String? password;
}

class _PatientEditor extends StatefulWidget {
  const _PatientEditor({this.initial});
  final AdminPatient? initial;

  @override
  State<_PatientEditor> createState() => _PatientEditorState();
}

class _PatientEditorState extends State<_PatientEditor> {
  final _formKey = GlobalKey<FormState>();
  late final TextEditingController _phone;
  late final TextEditingController _name;
  late final TextEditingController _age;
  late final TextEditingController _province;
  late final TextEditingController _city;
  late final TextEditingController _weight;
  late final TextEditingController _activity;
  late final TextEditingController _halfLife;
  late final TextEditingController _recovery;
  late final TextEditingController _password;
  late String _gender;
  late String _type;
  late bool _inhibitor;

  bool get creating => widget.initial == null;

  @override
  void initState() {
    super.initState();
    final item = widget.initial;
    _phone = TextEditingController(text: item?.phone ?? '');
    _name = TextEditingController(text: item?.name ?? '');
    _age = TextEditingController(text: _numberText(item?.age));
    _province = TextEditingController(text: item?.province ?? '');
    _city = TextEditingController(text: item?.city ?? '');
    _weight = TextEditingController(text: _numberText(item?.weight));
    _activity =
        TextEditingController(text: _numberText(item?.baselineActivity));
    _halfLife = TextEditingController(text: _numberText(item?.halfLife));
    _recovery = TextEditingController(text: _numberText(item?.recoveryRate));
    _password = TextEditingController();
    _gender = item?.gender == 'female' ? 'female' : 'male';
    _type = <String>['A', 'B', 'VWD'].contains(item?.hemophiliaType)
        ? item!.hemophiliaType
        : 'A';
    _inhibitor = item?.inhibitor ?? false;
  }

  @override
  void dispose() {
    for (final controller in <TextEditingController>[
      _phone,
      _name,
      _age,
      _province,
      _city,
      _weight,
      _activity,
      _halfLife,
      _recovery,
      _password
    ]) controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => AlertDialog(
        title: Text(creating ? '新增患者' : '编辑患者'),
        content: SizedBox(
            width: 720,
            child: Form(
                key: _formKey,
                child: SingleChildScrollView(
                    child: Column(children: <Widget>[
                  _row(
                      _field(_phone, '手机号 *',
                          validator: (value) => _required(value, '手机号')),
                      _field(_name, '姓名 *',
                          validator: (value) => _required(value, '姓名'))),
                  _row(
                      _field(_password,
                          creating ? '密码 *（8-72 位，至少两类字符）' : '重置密码（留空不修改）',
                          obscure: true,
                          validator: (value) =>
                              creating || value != null && value.isNotEmpty
                                  ? _passwordError(value ?? '')
                                  : null),
                      _field(_age, '年龄',
                          keyboard: TextInputType.number,
                          validator: (value) =>
                              _range(value, '年龄', 0, 120, integer: true))),
                  _row(
                      _select<String>(
                          '性别',
                          _gender,
                          const <String, String>{'male': '男', 'female': '女'},
                          (value) => setState(() => _gender = value!)),
                      _select<String>(
                          '血友病类型',
                          _type,
                          const <String, String>{
                            'A': '血友病 A',
                            'B': '血友病 B',
                            'VWD': 'VWD'
                          },
                          (value) => setState(() => _type = value!))),
                  _row(_field(_province, '省份'), _field(_city, '城市')),
                  _row(
                      _field(_weight, '体重（kg）',
                          keyboard: TextInputType.number,
                          validator: (value) => _range(value, '体重', 0, 300)),
                      _field(_activity, '基础活性（0-100）',
                          keyboard: TextInputType.number,
                          validator: (value) => _range(value, '基础活性', 0, 100))),
                  _row(
                      _field(_halfLife, '半衰期（小时）',
                          keyboard: TextInputType.number,
                          validator: (value) => _range(value, '半衰期', 0, 1000)),
                      _field(_recovery, '回收率',
                          keyboard: TextInputType.number,
                          validator: (value) => _range(value, '回收率', 0, 1000))),
                  SwitchListTile(
                      contentPadding: EdgeInsets.zero,
                      value: _inhibitor,
                      onChanged: (value) => setState(() => _inhibitor = value),
                      title: const Text('存在抑制物')),
                ])))),
        actions: <Widget>[
          TextButton(
              onPressed: () => Navigator.pop(context), child: const Text('取消')),
          FilledButton(
              onPressed: _save, child: Text(creating ? '创建患者' : '保存修改'))
        ],
      );

  void _save() {
    if (!_formKey.currentState!.validate()) return;
    final patient = AdminPatient(
        id: widget.initial?.id ?? 0,
        phone: _phone.text.trim(),
        name: _name.text.trim(),
        gender: _gender,
        age: int.tryParse(_age.text.trim()),
        hemophiliaType: _type,
        province: _province.text.trim(),
        city: _city.text.trim(),
        weight: _doubleOrNull(_weight.text),
        baselineActivity: _doubleOrNull(_activity.text),
        halfLife: _doubleOrNull(_halfLife.text),
        recoveryRate: _doubleOrNull(_recovery.text),
        inhibitor: _inhibitor,
        registrationDate: widget.initial?.registrationDate);
    Navigator.pop(
        context,
        AdminPatientDraft(
            patient: patient,
            password: _password.text.isEmpty ? null : _password.text));
  }

  Widget _row(Widget first, Widget second) => LayoutBuilder(
      builder: (context, constraints) => constraints.maxWidth < 500
          ? Column(
              children: <Widget>[first, const SizedBox(height: 12), second])
          : Row(children: <Widget>[
              Expanded(child: first),
              const SizedBox(width: 12),
              Expanded(child: second)
            ]));
  Widget _field(TextEditingController controller, String label,
          {bool obscure = false,
          TextInputType? keyboard,
          String? Function(String?)? validator}) =>
      Padding(
          padding: const EdgeInsets.only(bottom: 12),
          child: TextFormField(
              controller: controller,
              obscureText: obscure,
              keyboardType: keyboard,
              decoration: InputDecoration(labelText: label),
              validator: validator));
  Widget _select<T>(String label, String value, Map<String, String> values,
          ValueChanged<String?> onChanged) =>
      Padding(
          padding: const EdgeInsets.only(bottom: 12),
          child: DropdownButtonFormField<String>(
              initialValue: value,
              decoration: InputDecoration(labelText: label),
              items: values.entries
                  .map((entry) => DropdownMenuItem<String>(
                      value: entry.key, child: Text(entry.value)))
                  .toList(),
              onChanged: onChanged));
}

class AdminDoctorDraft {
  const AdminDoctorDraft({required this.doctor, this.password});
  final AdminDoctor doctor;
  final String? password;
}

class _DoctorEditor extends StatefulWidget {
  const _DoctorEditor({this.initial});
  final AdminDoctor? initial;

  @override
  State<_DoctorEditor> createState() => _DoctorEditorState();
}

class _DoctorEditorState extends State<_DoctorEditor> {
  final _formKey = GlobalKey<FormState>();
  late final TextEditingController _phone;
  late final TextEditingController _name;
  late final TextEditingController _hospital;
  late final TextEditingController _department;
  late final TextEditingController _password;
  late bool _status;

  bool get creating => widget.initial == null;

  @override
  void initState() {
    super.initState();
    final item = widget.initial;
    _phone = TextEditingController(text: item?.phone ?? '');
    _name = TextEditingController(text: item?.name ?? '');
    _hospital = TextEditingController(text: item?.hospital ?? '');
    _department = TextEditingController(text: item?.department ?? '');
    _password = TextEditingController();
    _status = item?.status ?? true;
  }

  @override
  void dispose() {
    for (final controller in <TextEditingController>[
      _phone,
      _name,
      _hospital,
      _department,
      _password
    ]) controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => AlertDialog(
        title: Text(creating ? '新增医生' : '编辑医生'),
        content: SizedBox(
            width: 590,
            child: Form(
                key: _formKey,
                child: SingleChildScrollView(
                    child: Column(children: <Widget>[
                  _field(_name, '姓名 *'),
                  _field(_phone, '手机号 *'),
                  _field(_hospital, '医院'),
                  _field(_department, '科室'),
                  _field(_password,
                      creating ? '密码 *（8-72 位，至少两类字符）' : '重置密码（留空不修改）',
                      obscure: true,
                      validator: (value) =>
                          creating || value != null && value.isNotEmpty
                              ? _passwordError(value ?? '')
                              : null),
                  if (!creating)
                    SwitchListTile(
                        contentPadding: EdgeInsets.zero,
                        title: const Text('账号状态'),
                        subtitle: Text(_status ? '启用中' : '已禁用'),
                        value: _status,
                        onChanged: (value) => setState(() => _status = value)),
                ])))),
        actions: <Widget>[
          TextButton(
              onPressed: () => Navigator.pop(context), child: const Text('取消')),
          FilledButton(
              onPressed: _save, child: Text(creating ? '创建医生' : '保存修改'))
        ],
      );

  Widget _field(TextEditingController controller, String label,
          {bool obscure = false, String? Function(String?)? validator}) =>
      Padding(
          padding: const EdgeInsets.only(bottom: 12),
          child: TextFormField(
              controller: controller,
              obscureText: obscure,
              decoration: InputDecoration(labelText: label),
              validator: validator ??
                  (value) => _required(value, label.replaceAll(' *', ''))));

  void _save() {
    if (!_formKey.currentState!.validate()) return;
    final doctor = AdminDoctor(
        id: widget.initial?.id ?? 0,
        phone: _phone.text.trim(),
        name: _name.text.trim(),
        hospital: _hospital.text.trim(),
        department: _department.text.trim(),
        status: _status,
        createdAt: widget.initial?.createdAt);
    Navigator.pop(
        context,
        AdminDoctorDraft(
            doctor: doctor,
            password: _password.text.isEmpty ? null : _password.text));
  }
}

String? _required(String? value, String label) =>
    value == null || value.trim().isEmpty ? '请输入$label' : null;

String? _range(String? value, String label, double min, double max,
    {bool integer = false}) {
  if (value == null || value.trim().isEmpty) return null;
  final number = double.tryParse(value.trim());
  if (number == null ||
      number < min ||
      number > max ||
      integer && number != number.roundToDouble())
    return '$label需在 $min-$max 范围内';
  return null;
}

String? _passwordError(String value) {
  if (value.length < 8 || value.length > 72) return '密码长度需为 8-72 位';
  var classes = 0;
  if (RegExp(r'[A-Za-z]').hasMatch(value)) classes++;
  if (RegExp(r'[0-9]').hasMatch(value)) classes++;
  if (RegExp(r'[^A-Za-z0-9]').hasMatch(value)) classes++;
  return classes < 2 ? '密码至少包含字母、数字、符号中的两类' : null;
}

double? _doubleOrNull(String value) =>
    value.trim().isEmpty ? null : double.tryParse(value.trim());

String _numberText(num? value) => value == null ? '' : '$value';

String _genderLabel(String gender) => gender == 'female'
    ? '女'
    : gender == 'male'
        ? '男'
        : gender;

String _messageStatusLabel(String value) => value == 'replied'
    ? '已回复'
    : value == 'pending'
        ? '待回复'
        : value.isEmpty
            ? '未知'
            : value;

String _logTypeLabel(String value) =>
    <String, String>{
      'patient': '患者',
      'doctor': '医生',
      'admin': '管理员',
      'super_admin': '超级管理员'
    }[value] ??
    (value.isEmpty ? '-' : value);

String _formatDate(DateTime? value) => value == null
    ? '-'
    : '${value.year}-${value.month.toString().padLeft(2, '0')}-${value.day.toString().padLeft(2, '0')} ${value.hour.toString().padLeft(2, '0')}:${value.minute.toString().padLeft(2, '0')}';

String _dateOnly(DateTime value) =>
    '${value.year.toString().padLeft(4, '0')}-${value.month.toString().padLeft(2, '0')}-${value.day.toString().padLeft(2, '0')}';

DateTime? _parseDate(String value) => DateTime.tryParse(value.trim());

DataCell _dataCell(String value, {int maxLines = 2}) => DataCell(ConstrainedBox(
    constraints: const BoxConstraints(maxWidth: 220),
    child: Text(value, maxLines: maxLines, overflow: TextOverflow.ellipsis)));
