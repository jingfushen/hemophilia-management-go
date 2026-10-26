import 'package:flutter/material.dart';

import '../../core/app_controller.dart';
import '../../core/app_theme.dart';
import '../../shared/widgets.dart';
import 'doctor_api.dart';
import 'doctor_sections.dart';

/// Responsive doctor workspace.  The app route performs the initial role
/// guard; the second guard here keeps the page safe when it is embedded or
/// reached directly in a test.
class DoctorShellPage extends StatefulWidget {
  const DoctorShellPage({super.key});

  @override
  State<DoctorShellPage> createState() => _DoctorShellPageState();
}

class _DoctorShellPageState extends State<DoctorShellPage> {
  int _selectedIndex = 0;
  final Map<int, Widget> _sectionCache = <int, Widget>{};

  static const _destinations = <_DoctorDestination>[
    _DoctorDestination('总览', Icons.dashboard_rounded),
    _DoctorDestination('患者', Icons.groups_rounded),
    _DoctorDestination('注射记录', Icons.vaccines_rounded),
    _DoctorDestination('留言', Icons.forum_rounded),
    _DoctorDestination('个人资料', Icons.badge_rounded),
  ];

  Widget _section(BuildContext context, int index) {
    final cached = _sectionCache[index];
    if (cached != null) return cached;
    final controller = AppScope.of(context);
    final api = DoctorApi(controller.api);
    final doctorId = controller.session?.userId ?? 0;
    final created = switch (index) {
      0 => DoctorOverviewSection(api: api),
      1 => DoctorPatientsSection(api: api),
      2 => DoctorRecordsSection(api: api),
      3 => DoctorMessagesSection(api: api, doctorId: doctorId),
      _ => DoctorProfileSection(api: api, doctorId: doctorId),
    };
    _sectionCache[index] = created;
    return created;
  }

  Future<void> _logout(BuildContext context) async {
    await AppScope.of(context).clearSession();
    if (!context.mounted) return;
    Navigator.pushNamedAndRemoveUntil(context, '/', (_) => false);
  }

  @override
  Widget build(BuildContext context) {
    final controller = AppScope.of(context);
    if (!controller.isAuthenticated)
      return const _DoctorGuardPage(message: '请先登录医生账号');
    if (!controller.canAccess('doctor'))
      return const _DoctorGuardPage(message: '当前账号无权访问医生工作台');

    final compact = MediaQuery.sizeOf(context).width < 900;
    final title = _destinations[_selectedIndex].label;
    final content = _section(context, _selectedIndex);
    return Scaffold(
      appBar: AppBar(
        automaticallyImplyLeading: false,
        titleSpacing: compact ? 20 : 28,
        title: Row(children: <Widget>[
          if (!compact) ...<Widget>[
            const AppLogo(compact: true),
            const SizedBox(width: 12)
          ],
          Text(title),
        ]),
        actions: <Widget>[
          if (!compact)
            Flexible(
                child: Text(controller.session?.displayName ?? '医生',
                    overflow: TextOverflow.ellipsis,
                    style:
                        const TextStyle(color: Colors.black54, fontSize: 13))),
          const SizedBox(width: 8),
          IconButton(
              tooltip: '退出登录',
              onPressed: () => _logout(context),
              icon: const Icon(Icons.logout_rounded)),
          const SizedBox(width: 10),
        ],
      ),
      body: compact
          ? content
          : Row(children: <Widget>[
              _rail(context),
              const VerticalDivider(width: 1),
              Expanded(child: content),
            ]),
      bottomNavigationBar: compact
          ? NavigationBar(
              selectedIndex: _selectedIndex,
              onDestinationSelected: (index) =>
                  setState(() => _selectedIndex = index),
              destinations: _destinations
                  .map((item) => NavigationDestination(
                      icon: Icon(item.icon), label: item.label))
                  .toList(),
            )
          : null,
    );
  }

  Widget _rail(BuildContext context) => NavigationRail(
        selectedIndex: _selectedIndex,
        onDestinationSelected: (index) =>
            setState(() => _selectedIndex = index),
        labelType: NavigationRailLabelType.all,
        groupAlignment: -0.8,
        leading: Padding(
            padding: const EdgeInsets.fromLTRB(8, 10, 8, 24),
            child: DecoratedBox(
                decoration: BoxDecoration(
                    color: AppTheme.mint,
                    borderRadius: BorderRadius.circular(16)),
                child: const Padding(
                    padding: EdgeInsets.all(14),
                    child: Icon(Icons.medical_services_rounded,
                        color: AppTheme.teal)))),
        destinations: _destinations
            .map((item) => NavigationRailDestination(
                icon: Icon(item.icon),
                selectedIcon: Icon(item.icon),
                label: Text(item.label)))
            .toList(),
      );
}

class _DoctorDestination {
  const _DoctorDestination(this.label, this.icon);
  final String label;
  final IconData icon;
}

class _DoctorGuardPage extends StatelessWidget {
  const _DoctorGuardPage({required this.message});
  final String message;
  @override
  Widget build(BuildContext context) => Scaffold(
        body: Center(
          child: MedicalCard(
            padding: const EdgeInsets.all(30),
            child: Column(mainAxisSize: MainAxisSize.min, children: <Widget>[
              Icon(Icons.lock_outline_rounded,
                  size: 48, color: Theme.of(context).colorScheme.primary),
              const SizedBox(height: 14),
              Text(message,
                  style: Theme.of(context).textTheme.titleMedium,
                  textAlign: TextAlign.center),
              const SizedBox(height: 18),
              ElevatedButton.icon(
                  onPressed: () => Navigator.pushReplacementNamed(
                      context, '/auth/doctor/login'),
                  icon: const Icon(Icons.login_rounded),
                  label: const Text('前往医生登录')),
            ]),
          ),
        ),
      );
}
