import 'package:flutter/material.dart';

import '../../core/api_client.dart';
import '../../core/app_controller.dart';
import '../../core/auth_api.dart';
import '../../shared/widgets.dart';

enum _LoginRole { patient, doctor, admin }

class PatientLoginPage extends StatefulWidget {
  const PatientLoginPage({super.key});
  @override
  State<PatientLoginPage> createState() =>
      _LoginPageState<PatientLoginPage>(_LoginRole.patient);
}

class DoctorLoginPage extends StatefulWidget {
  const DoctorLoginPage({super.key});
  @override
  State<DoctorLoginPage> createState() =>
      _LoginPageState<DoctorLoginPage>(_LoginRole.doctor);
}

class AdminLoginPage extends StatefulWidget {
  const AdminLoginPage({super.key});
  @override
  State<AdminLoginPage> createState() =>
      _LoginPageState<AdminLoginPage>(_LoginRole.admin);
}

class _LoginPageState<T extends StatefulWidget> extends State<T> {
  _LoginPageState(this.role);
  final _LoginRole role;
  final _formKey = GlobalKey<FormState>();
  final _account = TextEditingController();
  final _password = TextEditingController();
  bool _busy = false;
  String? _error;

  String get title => switch (role) {
        _LoginRole.patient => '患者登录',
        _LoginRole.doctor => '医生工作台',
        _LoginRole.admin => '管理员入口',
      };
  String get accountLabel => role == _LoginRole.admin ? '管理员账号' : '手机号';
  IconData get icon => switch (role) {
        _LoginRole.patient => Icons.person_rounded,
        _LoginRole.doctor => Icons.medical_services_rounded,
        _LoginRole.admin => Icons.admin_panel_settings_rounded,
      };

  @override
  void dispose() {
    _account.dispose();
    _password.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    if (!_formKey.currentState!.validate()) return;
    setState(() {
      _busy = true;
      _error = null;
    });
    final controller = AppScope.of(context);
    try {
      final auth = AuthApi(controller.api);
      final session = switch (role) {
        _LoginRole.patient =>
          await auth.loginPatient(_account.text, _password.text),
        _LoginRole.doctor =>
          await auth.loginDoctor(_account.text, _password.text),
        _LoginRole.admin =>
          await auth.loginAdmin(_account.text, _password.text),
      };
      await controller.setSession(session);
      if (!mounted) return;
      final target = role == _LoginRole.patient
          ? '/patient'
          : role == _LoginRole.doctor
              ? '/doctor'
              : '/admin';
      Navigator.pushNamedAndRemoveUntil(context, target, (route) => false);
    } on ApiException catch (error) {
      if (mounted) setState(() => _error = error.message);
    } on Object catch (error) {
      if (mounted) setState(() => _error = '登录失败：$error');
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final compact = MediaQuery.sizeOf(context).width < 720;
    return Scaffold(
      body: SafeArea(
        child: Center(
          child: SingleChildScrollView(
            padding: const EdgeInsets.all(20),
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 920),
              child: compact
                  ? _form(context)
                  : Row(children: <Widget>[
                      _intro(context),
                      const SizedBox(width: 24),
                      Expanded(child: _form(context))
                    ]),
            ),
          ),
        ),
      ),
    );
  }

  Widget _intro(BuildContext context) => Expanded(
        child: Padding(
          padding: const EdgeInsets.all(22),
          child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                AppLogo(
                    onTap: () => Navigator.pushNamedAndRemoveUntil(
                        context, '/', (route) => false)),
                const SizedBox(height: 54),
                Icon(icon,
                    size: 45, color: Theme.of(context).colorScheme.primary),
                const SizedBox(height: 18),
                Text('欢迎回来',
                    style: Theme.of(context)
                        .textTheme
                        .headlineSmall
                        ?.copyWith(fontWeight: FontWeight.w800)),
                const SizedBox(height: 8),
                Text('登录后即可安全访问你的医疗服务。',
                    style: Theme.of(context)
                        .textTheme
                        .bodyLarge
                        ?.copyWith(color: Colors.black54)),
              ]),
        ),
      );

  Widget _form(BuildContext context) => MedicalCard(
        padding: const EdgeInsets.all(28),
        child: Form(
          key: _formKey,
          child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                if (MediaQuery.sizeOf(context).width < 720) ...<Widget>[
                  AppLogo(),
                  const SizedBox(height: 25)
                ],
                Text(title,
                    style: Theme.of(context)
                        .textTheme
                        .headlineSmall
                        ?.copyWith(fontWeight: FontWeight.w800)),
                const SizedBox(height: 8),
                Text(role == _LoginRole.patient ? '使用注册手机号登录' : '请输入平台分配的账号信息',
                    style: const TextStyle(color: Colors.black54)),
                const SizedBox(height: 24),
                TextFormField(
                  controller: _account,
                  keyboardType: role == _LoginRole.admin
                      ? TextInputType.text
                      : TextInputType.phone,
                  decoration: InputDecoration(
                      labelText: accountLabel,
                      prefixIcon: Icon(role == _LoginRole.admin
                          ? Icons.badge_outlined
                          : Icons.phone_outlined)),
                  validator: (value) => value == null || value.trim().isEmpty
                      ? '请输入$accountLabel'
                      : null,
                ),
                const SizedBox(height: 14),
                TextFormField(
                  controller: _password,
                  obscureText: true,
                  decoration: const InputDecoration(
                      labelText: '密码',
                      prefixIcon: Icon(Icons.lock_outline_rounded)),
                  validator: (value) =>
                      value == null || value.length < 6 ? '密码至少 6 位' : null,
                  onFieldSubmitted: (_) => _submit(),
                ),
                if (_error != null) ...<Widget>[
                  const SizedBox(height: 14),
                  Text(_error!, style: TextStyle(color: Colors.redAccent))
                ],
                const SizedBox(height: 22),
                SizedBox(
                    width: double.infinity,
                    child: PrimaryButton(
                        label: '登录',
                        icon: Icons.arrow_forward_rounded,
                        busy: _busy,
                        onPressed: _submit)),
                const SizedBox(height: 8),
                Row(
                    mainAxisAlignment: MainAxisAlignment.spaceBetween,
                    children: <Widget>[
                      TextButton(
                          onPressed: () => Navigator.pushNamed(context, '/'),
                          child: const Text('返回首页')),
                      if (role == _LoginRole.patient)
                        TextButton(
                            onPressed: () => Navigator.pushNamed(
                                context, '/auth/patient/register'),
                            child: const Text('注册患者账号')),
                    ]),
              ]),
        ),
      );
}

class PatientRegisterPage extends StatefulWidget {
  const PatientRegisterPage({super.key});
  @override
  State<PatientRegisterPage> createState() => _PatientRegisterPageState();
}

class _PatientRegisterPageState extends State<PatientRegisterPage> {
  final _formKey = GlobalKey<FormState>();
  final _phone = TextEditingController();
  final _password = TextEditingController();
  final _name = TextEditingController();
  final _age = TextEditingController();
  final _province = TextEditingController();
  final _city = TextEditingController();
  final _halfLife = TextEditingController();
  final _recovery = TextEditingController();
  final _activity = TextEditingController(text: '0');
  final _weight = TextEditingController();
  String _gender = 'male';
  String _type = 'A';
  bool _inhibitor = false;
  bool _busy = false;
  String? _error;

  @override
  void dispose() {
    for (final c in <TextEditingController>[
      _phone,
      _password,
      _name,
      _age,
      _province,
      _city,
      _halfLife,
      _recovery,
      _activity,
      _weight
    ]) c.dispose();
    super.dispose();
  }

  String? _required(String? value, String label) =>
      value == null || value.trim().isEmpty ? '请输入$label' : null;
  double? _number(String text) => double.tryParse(text.trim());
  String? _rangeNumber(
    String? value,
    String label, {
    required double min,
    required double max,
    bool integer = false,
    bool allowEmpty = false,
    bool exclusiveMin = false,
  }) {
    final text = value?.trim() ?? '';
    if (text.isEmpty && allowEmpty) return null;
    if (text.isEmpty) return '请输入$label';
    final parsed =
        integer ? int.tryParse(text)?.toDouble() : double.tryParse(text);
    if (parsed == null || !parsed.isFinite) return '$label必须是数字';
    if (parsed < min || (exclusiveMin && parsed == min) || parsed > max) {
      return '$label应在 ${exclusiveMin ? '大于 ' : ''}$min–$max 范围内';
    }
    return null;
  }

  Future<void> _submit() async {
    if (!_formKey.currentState!.validate()) return;
    setState(() {
      _busy = true;
      _error = null;
    });
    final values = <String, dynamic>{
      'phone': _phone.text.trim(),
      'password': _password.text,
      'name': _name.text.trim(),
      'gender': _gender,
      'age': int.tryParse(_age.text.trim()),
      'hemophilia_type': _type,
      'province': _province.text.trim(),
      'city': _city.text.trim(),
      'half_life': _number(_halfLife.text),
      'recovery_rate': _number(_recovery.text),
      'inhibitor': _inhibitor ? 1 : 0,
      'baseline_activity': _number(_activity.text) ?? 0,
      'weight': _number(_weight.text),
    };
    try {
      await AuthApi(AppScope.of(context).api).registerPatient(values);
      if (!mounted) return;
      ScaffoldMessenger.of(context)
          .showSnackBar(const SnackBar(content: Text('注册成功，请登录')));
      Navigator.pushReplacementNamed(context, '/auth/patient/login');
    } on ApiException catch (error) {
      if (mounted) setState(() => _error = error.message);
    } on Object catch (error) {
      if (mounted) setState(() => _error = '注册失败：$error');
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) => Scaffold(
        appBar: AppBar(
            title: const Text('患者注册'),
            leading: BackButton(
                onPressed: () => Navigator.pushReplacementNamed(
                    context, '/auth/patient/login'))),
        body: SingleChildScrollView(
          padding: const EdgeInsets.fromLTRB(20, 8, 20, 40),
          child: Center(
              child: ConstrainedBox(
                  constraints: const BoxConstraints(maxWidth: 760),
                  child: MedicalCard(
                      padding: const EdgeInsets.all(26),
                      child: Form(key: _formKey, child: _fields(context))))),
        ),
      );

  Widget _fields(BuildContext context) =>
      Column(crossAxisAlignment: CrossAxisAlignment.start, children: <Widget>[
        Text('创建患者档案',
            style: Theme.of(context)
                .textTheme
                .headlineSmall
                ?.copyWith(fontWeight: FontWeight.w800)),
        const SizedBox(height: 8),
        const Text('带 * 的信息用于建立基础医疗档案。',
            style: TextStyle(color: Colors.black54)),
        const SizedBox(height: 24),
        _row(<Widget>[
          _field(_phone, '手机号 *', validator: (v) => _required(v, '手机号')),
          _field(_name, '姓名 *', validator: (v) => _required(v, '姓名'))
        ]),
        const SizedBox(height: 14),
        _row(<Widget>[
          _field(_password, '密码 *（至少 6 位）',
              obscure: true,
              validator: (v) => v == null || v.length < 6 ? '密码至少 6 位' : null),
          _field(_age, '年龄 *',
              keyboard: TextInputType.number,
              validator: (v) =>
                  _rangeNumber(v, '年龄', min: 0, max: 120, integer: true))
        ]),
        const SizedBox(height: 14),
        _row(<Widget>[
          _dropdown(
              '性别 *',
              _gender,
              <String, String>{'male': '男', 'female': '女'},
              (v) => setState(() => _gender = v!)),
          _dropdown(
              '类型 *',
              _type,
              <String, String>{'A': '血友病 A', 'B': '血友病 B', 'VWD': 'VWD'},
              (v) => setState(() => _type = v!))
        ]),
        const SizedBox(height: 14),
        _row(<Widget>[
          _field(_province, '省份 *', validator: (v) => _required(v, '省份')),
          _field(_city, '城市 *', validator: (v) => _required(v, '城市'))
        ]),
        const SizedBox(height: 14),
        _row(<Widget>[
          _field(_activity, '基础活性（0–100）',
              keyboard: TextInputType.number,
              validator: (v) => _rangeNumber(v, '基础活性', min: 0, max: 100)),
          _field(_weight, '体重（kg） *',
              keyboard: TextInputType.number,
              validator: (v) =>
                  _rangeNumber(v, '体重', min: 0, max: 300, exclusiveMin: true))
        ]),
        const SizedBox(height: 14),
        _row(<Widget>[
          _field(_halfLife, '半衰期（小时，可选）',
              keyboard: TextInputType.number,
              validator: (v) => _rangeNumber(v, '半衰期',
                  min: 0, max: 999.99, allowEmpty: true)),
          _field(_recovery, '回收率（可选）',
              keyboard: TextInputType.number,
              validator: (v) =>
                  _rangeNumber(v, '回收率', min: 0, max: 999.99, allowEmpty: true))
        ]),
        SwitchListTile(
            contentPadding: EdgeInsets.zero,
            title: const Text('存在抑制物'),
            subtitle: const Text('如有检测记录，请勾选'),
            value: _inhibitor,
            onChanged: (value) => setState(() => _inhibitor = value)),
        if (_error != null)
          Text(_error!, style: const TextStyle(color: Colors.redAccent)),
        const SizedBox(height: 15),
        SizedBox(
            width: double.infinity,
            child: PrimaryButton(
                label: '提交注册',
                icon: Icons.check_rounded,
                busy: _busy,
                onPressed: _submit)),
      ]);

  Widget _row(List<Widget> children) => LayoutBuilder(
      builder: (context, constraints) => constraints.maxWidth < 500
          ? Column(
              children: children
                  .map((child) => Padding(
                      padding: const EdgeInsets.only(bottom: 0), child: child))
                  .toList())
          : Row(
              children: children
                  .map((child) => Expanded(
                      child: Padding(
                          padding: const EdgeInsets.only(right: 10),
                          child: child)))
                  .toList()));
  Widget _field(TextEditingController c, String label,
          {bool obscure = false,
          TextInputType? keyboard,
          String? Function(String?)? validator}) =>
      TextFormField(
          controller: c,
          obscureText: obscure,
          keyboardType: keyboard,
          decoration: InputDecoration(labelText: label),
          validator: validator);
  Widget _dropdown(String label, String value, Map<String, String> values,
          ValueChanged<String?> onChanged) =>
      DropdownButtonFormField<String>(
          initialValue: value,
          decoration: InputDecoration(labelText: label),
          items: values.entries
              .map((e) => DropdownMenuItem(value: e.key, child: Text(e.value)))
              .toList(),
          onChanged: onChanged);
}
