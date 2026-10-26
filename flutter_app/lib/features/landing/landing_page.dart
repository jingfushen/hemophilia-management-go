// ignore: deprecated_member_use
import 'dart:html' as html;

import 'package:flutter/material.dart';

import '../../core/app_controller.dart';
import '../../core/app_theme.dart';
import '../../shared/widgets.dart';

class LandingPage extends StatelessWidget {
  const LandingPage({super.key});

  @override
  Widget build(BuildContext context) {
    final controller = AppScope.of(context);
    final width = MediaQuery.sizeOf(context).width;
    final compact = width < 760;
    return Scaffold(
      body: SafeArea(
        child: CustomScrollView(
          slivers: <Widget>[
            SliverToBoxAdapter(child: _TopBar(compact: compact)),
            SliverToBoxAdapter(
                child: _Hero(compact: compact, controller: controller)),
            SliverToBoxAdapter(child: _EntryGrid(compact: compact)),
            SliverToBoxAdapter(child: _TrustBand(compact: compact)),
            SliverToBoxAdapter(child: _Footer()),
          ],
        ),
      ),
    );
  }
}

class _TopBar extends StatelessWidget {
  const _TopBar({required this.compact});

  final bool compact;

  @override
  Widget build(BuildContext context) => Padding(
        padding:
            EdgeInsets.fromLTRB(compact ? 20 : 56, 22, compact ? 20 : 56, 8),
        child: Row(
          children: <Widget>[
            AppLogo(
                onTap: () => Navigator.of(context).pushReplacementNamed('/')),
            const Spacer(),
            if (!compact) ...<Widget>[
              TextButton(
                  onPressed: () => Navigator.pushNamed(context, '/calculators'),
                  child: const Text('健康工具')),
              const SizedBox(width: 8),
              OutlinedButton(
                  onPressed: () =>
                      Navigator.pushNamed(context, '/auth/patient/login'),
                  child: const Text('登录')),
            ] else
              IconButton(
                tooltip: '登录',
                onPressed: () =>
                    Navigator.pushNamed(context, '/auth/patient/login'),
                icon: const Icon(Icons.login_rounded),
              ),
          ],
        ),
      );
}

class _Hero extends StatelessWidget {
  const _Hero({required this.compact, required this.controller});

  final bool compact;
  final AppController controller;

  @override
  Widget build(BuildContext context) {
    final action = controller.isAuthenticated
        ? _roleAction(context, controller.role!)
        : ElevatedButton.icon(
            onPressed: () =>
                Navigator.pushNamed(context, '/auth/patient/login'),
            icon: const Icon(Icons.arrow_forward_rounded),
            label: const Text('进入患者服务'),
          );
    final copy = Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        const Text('Hemophilia Care',
            style: TextStyle(
                color: AppTheme.teal,
                fontWeight: FontWeight.w800,
                letterSpacing: 1.3)),
        const SizedBox(height: 17),
        Text(
          '让每一次治疗，\n都更有把握。',
          style: Theme.of(context).textTheme.displaySmall?.copyWith(
                color: AppTheme.ink,
                fontWeight: FontWeight.w900,
                height: 1.12,
                fontSize: compact ? 38 : 54,
              ),
        ),
        const SizedBox(height: 18),
        Text(
          '连接患者、医生和照护团队，记录用药、跟踪活性，\n让重要的健康信息随时可见。',
          style: Theme.of(context)
              .textTheme
              .titleMedium
              ?.copyWith(color: Colors.black54, height: 1.6),
        ),
        const SizedBox(height: 26),
        action,
      ],
    );
    final visual = Container(
      height: compact ? 220 : 330,
      decoration: BoxDecoration(
        gradient: const LinearGradient(
            colors: <Color>[Color(0xffd7f0e9), Color(0xffeef9f6)]),
        borderRadius: BorderRadius.circular(32),
      ),
      child: Stack(
        children: <Widget>[
          Positioned(
              right: -30,
              top: -45,
              child: _Orb(size: 190, color: Colors.white.withAlpha(90))),
          Positioned(
              left: -38,
              bottom: -64,
              child: _Orb(size: 180, color: AppTheme.teal.withAlpha(18))),
          Center(
            child: Container(
              width: compact ? 125 : 170,
              height: compact ? 125 : 170,
              decoration: BoxDecoration(
                  color: Colors.white.withAlpha(220), shape: BoxShape.circle),
              child: Icon(Icons.favorite_rounded,
                  color: AppTheme.coral, size: compact ? 65 : 88),
            ),
          ),
          Positioned(
            left: 24,
            bottom: 20,
            child: StatusChip(label: '安全记录 · 随时同步', color: AppTheme.teal),
          ),
        ],
      ),
    );
    return AdaptivePagePadding(
      maxWidth: 1240,
      child: compact
          ? Column(children: <Widget>[copy, const SizedBox(height: 34), visual])
          : Row(
              crossAxisAlignment: CrossAxisAlignment.center,
              children: <Widget>[
                Expanded(flex: 11, child: copy),
                const SizedBox(width: 70),
                Expanded(flex: 9, child: visual)
              ],
            ),
    );
  }

  Widget _roleAction(BuildContext context, String role) => ElevatedButton.icon(
        onPressed: () => Navigator.pushNamed(context, '/$role'),
        icon: const Icon(Icons.dashboard_rounded),
        label: const Text('继续进入工作台'),
      );
}

class _Orb extends StatelessWidget {
  const _Orb({required this.size, required this.color});

  final double size;
  final Color color;

  @override
  Widget build(BuildContext context) => Container(
      width: size,
      height: size,
      decoration: BoxDecoration(color: color, shape: BoxShape.circle));
}

class _EntryGrid extends StatelessWidget {
  const _EntryGrid({required this.compact});

  final bool compact;

  @override
  Widget build(BuildContext context) {
    final entries = <_Entry>[
      _Entry('患者服务', '记录治疗、查看留言与个人健康档案', Icons.person_rounded, AppTheme.teal,
          '/auth/patient/login'),
      _Entry('医生工作台', '查看患者留言，协作跟进治疗方案', Icons.medical_services_rounded,
          const Color(0xff4c68a1), '/auth/doctor/login'),
      _Entry('管理员入口', '管理平台数据与服务运行状态', Icons.admin_panel_settings_rounded,
          const Color(0xff8a5a35), '/auth/admin/login'),
      _Entry('半衰期计算器', '使用公开工具进行用药估算', Icons.calculate_rounded, AppTheme.coral,
          '/calculators'),
    ];
    return AdaptivePagePadding(
      maxWidth: 1240,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          const SizedBox(height: 28),
          Text('选择你的入口',
              style: Theme.of(context)
                  .textTheme
                  .titleLarge
                  ?.copyWith(fontWeight: FontWeight.w800)),
          const SizedBox(height: 16),
          GridView.builder(
            shrinkWrap: true,
            physics: const NeverScrollableScrollPhysics(),
            itemCount: entries.length,
            gridDelegate: SliverGridDelegateWithFixedCrossAxisCount(
              crossAxisCount: compact ? 1 : 2,
              crossAxisSpacing: 16,
              mainAxisSpacing: 16,
              mainAxisExtent: compact ? 106 : 124,
            ),
            itemBuilder: (context, index) => _EntryCard(entry: entries[index]),
          ),
          const SizedBox(height: 14),
          _LegacyEntry(onTap: () => html.window.open('/医学影像浏览器/', '_self')),
        ],
      ),
    );
  }
}

class _Entry {
  const _Entry(this.title, this.description, this.icon, this.color, this.route);
  final String title;
  final String description;
  final IconData icon;
  final Color color;
  final String route;
}

class _EntryCard extends StatelessWidget {
  const _EntryCard({required this.entry});
  final _Entry entry;

  @override
  Widget build(BuildContext context) => InkWell(
        onTap: () => Navigator.pushNamed(context, entry.route),
        borderRadius: BorderRadius.circular(20),
        child: MedicalCard(
          padding: const EdgeInsets.symmetric(horizontal: 20, vertical: 18),
          child: Row(
            children: <Widget>[
              Container(
                width: 54,
                height: 54,
                decoration: BoxDecoration(
                    color: entry.color.withAlpha(24),
                    borderRadius: BorderRadius.circular(17)),
                child: Icon(entry.icon, color: entry.color),
              ),
              const SizedBox(width: 16),
              Expanded(
                child: Column(
                  mainAxisAlignment: MainAxisAlignment.center,
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: <Widget>[
                    Text(entry.title,
                        style: Theme.of(context)
                            .textTheme
                            .titleMedium
                            ?.copyWith(fontWeight: FontWeight.w800)),
                    const SizedBox(height: 5),
                    Text(entry.description,
                        style: const TextStyle(color: Colors.black54),
                        maxLines: 2,
                        overflow: TextOverflow.ellipsis),
                  ],
                ),
              ),
              Icon(Icons.chevron_right_rounded, color: entry.color),
            ],
          ),
        ),
      );
}

class _LegacyEntry extends StatelessWidget {
  const _LegacyEntry({required this.onTap});
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) => OutlinedButton.icon(
        onPressed: onTap,
        icon: const Icon(Icons.image_search_rounded),
        label: const Text('打开旧版 DICOM 医学影像浏览器'),
        style: OutlinedButton.styleFrom(
            alignment: Alignment.centerLeft, padding: const EdgeInsets.all(18)),
      );
}

class _TrustBand extends StatelessWidget {
  const _TrustBand({required this.compact});
  final bool compact;

  @override
  Widget build(BuildContext context) => Container(
        margin: EdgeInsets.only(
            top: 28, left: compact ? 20 : 56, right: compact ? 20 : 56),
        padding: const EdgeInsets.symmetric(horizontal: 24, vertical: 20),
        decoration: BoxDecoration(
            color: const Color(0xffeaf6f2),
            borderRadius: BorderRadius.circular(20)),
        child: Wrap(
          spacing: 28,
          runSpacing: 12,
          children: const <Widget>[
            _TrustItem(Icons.lock_outline_rounded, '登录后才访问个人资料'),
            _TrustItem(Icons.sync_rounded, '治疗记录集中管理'),
            _TrustItem(Icons.support_agent_rounded, '医患沟通更清晰'),
          ],
        ),
      );
}

class _TrustItem extends StatelessWidget {
  const _TrustItem(this.icon, this.label);
  final IconData icon;
  final String label;
  @override
  Widget build(BuildContext context) =>
      Row(mainAxisSize: MainAxisSize.min, children: <Widget>[
        Icon(icon, size: 19, color: AppTheme.teal),
        const SizedBox(width: 8),
        Text(label)
      ]);
}

class _Footer extends StatelessWidget {
  @override
  Widget build(BuildContext context) => const Padding(
        padding: EdgeInsets.symmetric(horizontal: 24, vertical: 30),
        child: Center(
            child: Text('血友病综合医疗服务 · 以患者安全为先',
                style: TextStyle(color: Colors.black45, fontSize: 12))),
      );
}
