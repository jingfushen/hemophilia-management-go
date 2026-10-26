import 'package:flutter/material.dart';

import 'pharmacokinetics.dart';

/// Public, unauthenticated calculators for common haemophilia treatment
/// estimates. The calculations are intentionally kept in [pharmacokinetics.dart]
/// so the UI never becomes the source of truth for a clinical formula.
class CalculatorsPage extends StatelessWidget {
  const CalculatorsPage({super.key});

  @override
  Widget build(BuildContext context) => DefaultTabController(
        length: 4,
        child: Scaffold(
          appBar: AppBar(
            title: const Text('血友病健康工具'),
            actions: <Widget>[
              IconButton(
                tooltip: '返回首页',
                onPressed: () =>
                    Navigator.of(context).pushReplacementNamed('/'),
                icon: const Icon(Icons.home_outlined),
              ),
            ],
            bottom: const TabBar(
              isScrollable: true,
              tabs: <Widget>[
                Tab(icon: Icon(Icons.timeline_rounded), text: '两点半衰期'),
                Tab(icon: Icon(Icons.medication_rounded), text: '个体化剂量'),
                Tab(icon: Icon(Icons.percent_rounded), text: '利用率'),
                Tab(icon: Icon(Icons.event_repeat_rounded), text: '多次注射计划'),
              ],
            ),
          ),
          body: const TabBarView(
            children: <Widget>[
              _TwoPointHalfLifeCalculator(),
              _PersonalizedDoseCalculator(),
              _UtilizationCalculator(),
              _InjectionPlanCalculator(),
            ],
          ),
        ),
      );
}

class _CalculatorScaffold extends StatelessWidget {
  const _CalculatorScaffold(
      {required this.title,
      required this.description,
      required this.input,
      required this.result});

  final String title;
  final String description;
  final Widget input;
  final Widget result;

  @override
  Widget build(BuildContext context) => LayoutBuilder(
        builder: (context, constraints) {
          final compact = constraints.maxWidth < 900;
          return SingleChildScrollView(
            padding: EdgeInsets.fromLTRB(
                compact ? 16 : 32, 24, compact ? 16 : 32, 36),
            child: Center(
              child: ConstrainedBox(
                constraints: const BoxConstraints(maxWidth: 1240),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: <Widget>[
                    Text(title,
                        style: Theme.of(context)
                            .textTheme
                            .headlineSmall
                            ?.copyWith(fontWeight: FontWeight.w800)),
                    const SizedBox(height: 8),
                    Text(description,
                        style: Theme.of(context)
                            .textTheme
                            .bodyLarge
                            ?.copyWith(color: Colors.black54, height: 1.45)),
                    const SizedBox(height: 20),
                    if (compact)
                      Column(children: <Widget>[
                        input,
                        const SizedBox(height: 16),
                        result
                      ])
                    else
                      Row(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: <Widget>[
                            Expanded(child: input),
                            const SizedBox(width: 20),
                            Expanded(child: result)
                          ]),
                    const SizedBox(height: 18),
                    const _MedicalDisclaimer(),
                  ],
                ),
              ),
            ),
          );
        },
      );
}

class _Panel extends StatelessWidget {
  const _Panel({required this.title, required this.icon, required this.child});

  final String title;
  final IconData icon;
  final Widget child;

  @override
  Widget build(BuildContext context) => Card(
        child: Padding(
          padding: const EdgeInsets.all(20),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Row(
                children: <Widget>[
                  Icon(icon, color: Theme.of(context).colorScheme.primary),
                  const SizedBox(width: 10),
                  Expanded(
                      child: Text(title,
                          style: Theme.of(context)
                              .textTheme
                              .titleMedium
                              ?.copyWith(fontWeight: FontWeight.w800))),
                ],
              ),
              const SizedBox(height: 18),
              child,
            ],
          ),
        ),
      );
}

class _FieldGrid extends StatelessWidget {
  const _FieldGrid({required this.children});

  final List<Widget> children;

  @override
  Widget build(BuildContext context) => LayoutBuilder(
        builder: (context, constraints) {
          const gap = 12.0;
          final columns = constraints.maxWidth >= 550 ? 2 : 1;
          final width = columns == 1
              ? constraints.maxWidth
              : (constraints.maxWidth - gap) / 2;
          return Wrap(
            spacing: gap,
            runSpacing: gap,
            children: children
                .map((child) => SizedBox(width: width, child: child))
                .toList(),
          );
        },
      );
}

class _NumberInput extends StatelessWidget {
  const _NumberInput(
      {required this.controller,
      required this.label,
      required this.unit,
      this.helperText});

  final TextEditingController controller;
  final String label;
  final String unit;
  final String? helperText;

  @override
  Widget build(BuildContext context) => TextField(
        controller: controller,
        keyboardType: const TextInputType.numberWithOptions(decimal: true),
        textInputAction: TextInputAction.next,
        minLines: 1,
        decoration: InputDecoration(
          labelText: label,
          suffixText: unit,
          helperText: helperText,
          constraints: const BoxConstraints(minHeight: 56),
        ),
      );
}

class _ActionRow extends StatelessWidget {
  const _ActionRow({required this.onCalculate, required this.onReset});

  final VoidCallback onCalculate;
  final VoidCallback onReset;

  @override
  Widget build(BuildContext context) => Wrap(
        spacing: 10,
        runSpacing: 10,
        children: <Widget>[
          FilledButton.icon(
              onPressed: onCalculate,
              icon: const Icon(Icons.calculate_outlined),
              label: const Text('计算结果')),
          OutlinedButton.icon(
              onPressed: onReset,
              icon: const Icon(Icons.refresh_rounded),
              label: const Text('重置')),
        ],
      );
}

class _ErrorSummary extends StatelessWidget {
  const _ErrorSummary(this.errors);

  final List<String> errors;

  @override
  Widget build(BuildContext context) {
    if (errors.isEmpty) return const SizedBox.shrink();
    final scheme = Theme.of(context).colorScheme;
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(14),
      decoration: BoxDecoration(
          color: scheme.errorContainer,
          borderRadius: BorderRadius.circular(14)),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Row(children: <Widget>[
            Icon(Icons.error_outline_rounded, color: scheme.onErrorContainer),
            const SizedBox(width: 8),
            Text('请检查输入',
                style: TextStyle(
                    color: scheme.onErrorContainer,
                    fontWeight: FontWeight.w800))
          ]),
          const SizedBox(height: 6),
          ...errors.map((error) => Padding(
              padding: const EdgeInsets.only(top: 3),
              child: Text('• $error',
                  style: TextStyle(color: scheme.onErrorContainer)))),
        ],
      ),
    );
  }
}

class _MedicalDisclaimer extends StatelessWidget {
  const _MedicalDisclaimer();

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 14),
      decoration: BoxDecoration(
          color: scheme.secondaryContainer.withAlpha(150),
          borderRadius: BorderRadius.circular(16)),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Icon(Icons.info_outline_rounded,
              size: 20, color: scheme.onSecondaryContainer),
          const SizedBox(width: 10),
          Expanded(
              child: Text(
                  '医学免责声明：本工具仅用于教育和沟通中的估算，不构成诊断、处方或医嘱，不能替代医生的个体化判断。请将结果交由血友病专科医生核对后再决定治疗。',
                  style: TextStyle(
                      color: scheme.onSecondaryContainer, height: 1.45))),
        ],
      ),
    );
  }
}

class _ResultMetric extends StatelessWidget {
  const _ResultMetric(
      {required this.label, required this.value, this.emphasis = false});

  final String label;
  final String value;
  final bool emphasis;

  @override
  Widget build(BuildContext context) => Container(
        width: double.infinity,
        padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 14),
        decoration: BoxDecoration(
          color: emphasis
              ? Theme.of(context).colorScheme.primaryContainer
              : Theme.of(context)
                  .colorScheme
                  .surfaceContainerHighest
                  .withAlpha(110),
          borderRadius: BorderRadius.circular(14),
        ),
        child: Row(
          children: <Widget>[
            Expanded(
                child:
                    Text(label, style: const TextStyle(color: Colors.black54))),
            Text(value,
                style: Theme.of(context).textTheme.titleLarge?.copyWith(
                    fontWeight: FontWeight.w900,
                    color: emphasis
                        ? Theme.of(context).colorScheme.onPrimaryContainer
                        : null)),
          ],
        ),
      );
}

class _Steps extends StatelessWidget {
  const _Steps({required this.steps});

  final List<CalculationStep> steps;

  @override
  Widget build(BuildContext context) => Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text('计算步骤',
              style: Theme.of(context)
                  .textTheme
                  .titleSmall
                  ?.copyWith(fontWeight: FontWeight.w800)),
          const SizedBox(height: 10),
          ...steps.map(
            (step) => Padding(
              padding: const EdgeInsets.only(bottom: 10),
              child: Container(
                width: double.infinity,
                padding: const EdgeInsets.all(12),
                decoration: BoxDecoration(
                    color: Theme.of(context)
                        .colorScheme
                        .surfaceContainerHighest
                        .withAlpha(85),
                    borderRadius: BorderRadius.circular(12)),
                child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: <Widget>[
                      Text(step.title,
                          style: const TextStyle(fontWeight: FontWeight.w700)),
                      const SizedBox(height: 3),
                      Text(step.expression,
                          style: const TextStyle(
                              color: Colors.black54, height: 1.35))
                    ]),
              ),
            ),
          ),
        ],
      );
}

double? _readNumber(
    TextEditingController controller, String label, List<String> errors) {
  final value = double.tryParse(controller.text.trim());
  if (value == null || !value.isFinite) {
    errors.add('$label必须是有效数字。');
    return null;
  }
  return value;
}

// ---------------------------------------------------------------------------
// 1. Two-point half-life

class _TwoPointHalfLifeCalculator extends StatefulWidget {
  const _TwoPointHalfLifeCalculator();

  @override
  State<_TwoPointHalfLifeCalculator> createState() =>
      _TwoPointHalfLifeCalculatorState();
}

class _TwoPointHalfLifeCalculatorState
    extends State<_TwoPointHalfLifeCalculator> {
  final _deltaController = TextEditingController(text: '12');
  final _a1Controller = TextEditingController(text: '100');
  final _a2Controller = TextEditingController(text: '50');
  TwoPointHalfLifeResult? _result;
  List<String> _errors = <String>[];

  @override
  void dispose() {
    _deltaController.dispose();
    _a1Controller.dispose();
    _a2Controller.dispose();
    super.dispose();
  }

  void _calculate() {
    final errors = <String>[];
    final delta = _readNumber(_deltaController, '时间间隔 Δt ', errors);
    final a1 = _readNumber(_a1Controller, '第一点净活性 netA1 ', errors);
    final a2 = _readNumber(_a2Controller, '第二点净活性 netA2 ', errors);
    if (delta == null || a1 == null || a2 == null) {
      setState(() {
        _errors = errors;
        _result = null;
      });
      return;
    }
    try {
      final result = calculateTwoPointHalfLife(
          TwoPointHalfLifeInput(deltaTime: delta, netA1: a1, netA2: a2));
      setState(() {
        _errors = <String>[];
        _result = result;
      });
    } on CalculationInputException catch (error) {
      setState(() {
        _errors = error.messages;
        _result = null;
      });
    }
  }

  void _reset() => setState(() {
        _deltaController.text = '12';
        _a1Controller.text = '100';
        _a2Controller.text = '50';
        _errors = <String>[];
        _result = null;
      });

  @override
  Widget build(BuildContext context) => _CalculatorScaffold(
        title: '两点半衰期',
        description: '用两个时间点的净活性估算消除半衰期。先完成所有输入校验，再查看每一步的计算过程。',
        input: _Panel(
          title: '输入观测值',
          icon: Icons.edit_note_rounded,
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              _FieldGrid(children: <Widget>[
                _NumberInput(
                    controller: _deltaController,
                    label: '时间间隔 Δt',
                    unit: '小时',
                    helperText: '两次采样之间的时间'),
                _NumberInput(
                    controller: _a1Controller,
                    label: '第一点净活性 netA1',
                    unit: '%',
                    helperText: '必须大于 0'),
                _NumberInput(
                    controller: _a2Controller,
                    label: '第二点净活性 netA2',
                    unit: '%',
                    helperText: '应低于 netA1'),
              ]),
              const SizedBox(height: 16),
              _ActionRow(onCalculate: _calculate, onReset: _reset),
              const SizedBox(height: 14),
              _ErrorSummary(_errors),
            ],
          ),
        ),
        result: _Panel(
          title: '估算结果',
          icon: Icons.insights_rounded,
          child: _result == null
              ? const _EmptyResult(message: '填写左侧参数后点击“计算结果”。')
              : Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: <Widget>[
                    _ResultMetric(
                        label: '活性比 ratio = netA1 ÷ netA2',
                        value: _result!.ratio.toStringAsFixed(4)),
                    const SizedBox(height: 10),
                    _ResultMetric(
                        label: '估算半衰期 T½',
                        value: '${_result!.halfLife.toStringAsFixed(2)} 小时',
                        emphasis: true),
                    const SizedBox(height: 18),
                    _Steps(steps: _result!.steps),
                  ],
                ),
        ),
      );
}

// ---------------------------------------------------------------------------
// 2. Personalised dose

class _PersonalizedDoseCalculator extends StatefulWidget {
  const _PersonalizedDoseCalculator();

  @override
  State<_PersonalizedDoseCalculator> createState() =>
      _PersonalizedDoseCalculatorState();
}

class _PersonalizedDoseCalculatorState
    extends State<_PersonalizedDoseCalculator> {
  FactorType _factorType = FactorType.factorVIII;
  final _weightController = TextEditingController(text: '70');
  final _halfLifeController = TextEditingController(text: '12');
  final _intervalController = TextEditingController(text: '12');
  final _troughController = TextEditingController(text: '1');
  final _utilizationController = TextEditingController(text: '200');
  final _recoveryController = TextEditingController(text: '2');
  PersonalizedDoseResult? _result;
  List<String> _errors = <String>[];

  @override
  void dispose() {
    _weightController.dispose();
    _halfLifeController.dispose();
    _intervalController.dispose();
    _troughController.dispose();
    _utilizationController.dispose();
    _recoveryController.dispose();
    super.dispose();
  }

  void _setFactor(FactorType? value) {
    if (value == null) return;
    setState(() {
      _factorType = value;
      _halfLifeController.text = value.defaultIntervalHours.toStringAsFixed(0);
      _intervalController.text = value.defaultIntervalHours.toStringAsFixed(0);
      _utilizationController.text =
          value.defaultUtilizationPct.toStringAsFixed(0);
      _result = null;
      _errors = <String>[];
    });
  }

  void _calculate() {
    final errors = <String>[];
    final weight = _readNumber(_weightController, '体重 ', errors);
    final halfLife = _readNumber(_halfLifeController, '半衰期 ', errors);
    final interval = _readNumber(_intervalController, '给药间隔 ', errors);
    final trough = _readNumber(_troughController, '目标谷浓度 ', errors);
    final utilization = _readNumber(_utilizationController, '利用率 ', errors);
    final recovery = _readNumber(_recoveryController, '回收率 R ', errors);
    if (weight == null ||
        halfLife == null ||
        interval == null ||
        trough == null ||
        utilization == null ||
        recovery == null) {
      setState(() {
        _errors = errors;
        _result = null;
      });
      return;
    }
    try {
      final result = calculatePersonalizedDose(PersonalizedDoseInput(
          weightKg: weight,
          halfLifeHours: halfLife,
          intervalHours: interval,
          targetTrough: trough,
          utilizationPct: utilization,
          recovery: recovery));
      setState(() {
        _errors = <String>[];
        _result = result;
      });
    } on CalculationInputException catch (error) {
      setState(() {
        _errors = error.messages;
        _result = null;
      });
    }
  }

  void _reset() => setState(() {
        _factorType = FactorType.factorVIII;
        _weightController.text = '70';
        _halfLifeController.text = '12';
        _intervalController.text = '12';
        _troughController.text = '1';
        _utilizationController.text = '200';
        _recoveryController.text = '2';
        _errors = <String>[];
        _result = null;
      });

  @override
  Widget build(BuildContext context) => _CalculatorScaffold(
        title: '个体化剂量',
        description: '按半衰期次数、目标谷浓度、体重、利用率和回收率估算首次及维持剂量。原始值和 IU 取整值都会保留。',
        input: _Panel(
          title: '患者与药物参数',
          icon: Icons.tune_rounded,
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              DropdownButtonFormField<FactorType>(
                key: ValueKey<FactorType>(_factorType),
                initialValue: _factorType,
                decoration: const InputDecoration(
                    labelText: '因子类型', helperText: '切换后会带入常用间隔与利用率默认值'),
                items: FactorType.values
                    .map((type) => DropdownMenuItem<FactorType>(
                        value: type,
                        child: Text(
                            '${type.label} · k=${type.k.toStringAsFixed(0)}')))
                    .toList(),
                onChanged: _setFactor,
              ),
              const SizedBox(height: 12),
              _FieldGrid(children: <Widget>[
                _NumberInput(
                    controller: _weightController, label: '体重', unit: 'kg'),
                _NumberInput(
                    controller: _halfLifeController, label: '半衰期', unit: '小时'),
                _NumberInput(
                    controller: _intervalController, label: '给药间隔', unit: '小时'),
                _NumberInput(
                    controller: _troughController, label: '目标谷浓度', unit: '%'),
                _NumberInput(
                    controller: _utilizationController,
                    label: '利用率',
                    unit: '%',
                    helperText: 'A/VIII 常用 200%，B/IX 常用 100%'),
                _NumberInput(
                    controller: _recoveryController,
                    label: '回收率 R',
                    unit: 'R',
                    helperText: '用于维持剂量项 1 × weight ÷ R'),
              ]),
              const SizedBox(height: 16),
              _ActionRow(onCalculate: _calculate, onReset: _reset),
              const SizedBox(height: 14),
              _ErrorSummary(_errors),
            ],
          ),
        ),
        result: _Panel(
          title: '剂量结果',
          icon: Icons.medication_liquid_rounded,
          child: _result == null
              ? const _EmptyResult(message: '填写参数后查看剂量估算和公式步骤。')
              : Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: <Widget>[
                    _ResultMetric(
                        label: '半衰期次数 n',
                        value: _result!.halfLifeCount.toStringAsFixed(3)),
                    const SizedBox(height: 10),
                    _ResultMetric(
                        label: '首次剂量（原始值）',
                        value:
                            '${_result!.firstDoseRaw.toStringAsFixed(2)} IU'),
                    const SizedBox(height: 10),
                    _ResultMetric(
                        label: '首次剂量（IU 取整）',
                        value: '${_result!.firstDoseIu} IU',
                        emphasis: true),
                    const SizedBox(height: 10),
                    _ResultMetric(
                        label: '维持剂量（原始值）',
                        value:
                            '${_result!.maintenanceDoseRaw.toStringAsFixed(2)} IU'),
                    const SizedBox(height: 10),
                    _ResultMetric(
                        label: '维持剂量（IU 取整）',
                        value: '${_result!.maintenanceDoseIu} IU',
                        emphasis: true),
                    if (_result!.maintenanceDoseRaw < 0) ...<Widget>[
                      const SizedBox(height: 10),
                      const Text('提示：维持剂量原始计算结果小于 0，请让医生复核目标值与 R。',
                          style: TextStyle(
                              color: Colors.deepOrange, height: 1.35)),
                    ],
                    const SizedBox(height: 18),
                    _Steps(steps: _result!.steps),
                  ],
                ),
        ),
      );
}

// ---------------------------------------------------------------------------
// 3. Recovery/utilization

class _UtilizationCalculator extends StatefulWidget {
  const _UtilizationCalculator();

  @override
  State<_UtilizationCalculator> createState() => _UtilizationCalculatorState();
}

class _UtilizationCalculatorState extends State<_UtilizationCalculator> {
  FactorType _factorType = FactorType.factorVIII;
  final _doseController = TextEditingController(text: '1000');
  final _weightController = TextEditingController(text: '70');
  final _baselineController = TextEditingController(text: '1');
  final _observedController = TextEditingController(text: '20');
  UtilizationResult? _result;
  List<String> _errors = <String>[];

  @override
  void dispose() {
    _doseController.dispose();
    _weightController.dispose();
    _baselineController.dispose();
    _observedController.dispose();
    super.dispose();
  }

  void _setFactor(FactorType? value) => setState(() {
        if (value != null) _factorType = value;
        _result = null;
        _errors = <String>[];
      });

  void _calculate() {
    final errors = <String>[];
    final dose = _readNumber(_doseController, '输入剂量 ', errors);
    final weight = _readNumber(_weightController, '体重 ', errors);
    final baseline = _readNumber(_baselineController, '基础值 ', errors);
    final observed = _readNumber(_observedController, '观测峰值 ', errors);
    if (dose == null ||
        weight == null ||
        baseline == null ||
        observed == null) {
      setState(() {
        _errors = errors;
        _result = null;
      });
      return;
    }
    try {
      final result = calculateUtilization(UtilizationInput(
          factorType: _factorType,
          doseIu: dose,
          weightKg: weight,
          baseline: baseline,
          observedPeak: observed));
      setState(() {
        _errors = <String>[];
        _result = result;
      });
    } on CalculationInputException catch (error) {
      setState(() {
        _errors = error.messages;
        _result = null;
      });
    }
  }

  void _reset() => setState(() {
        _factorType = FactorType.factorVIII;
        _doseController.text = '1000';
        _weightController.text = '70';
        _baselineController.text = '1';
        _observedController.text = '20';
        _errors = <String>[];
        _result = null;
      });

  @override
  Widget build(BuildContext context) => _CalculatorScaffold(
        title: '利用率 / 回收率',
        description: '根据因子类型的 k 值、输入剂量、体重、基础值和实测峰值反推 R。观测峰值必须严格高于基础值。',
        input: _Panel(
          title: '输入峰值数据',
          icon: Icons.query_stats_rounded,
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              DropdownButtonFormField<FactorType>(
                key: ValueKey<FactorType>(_factorType),
                initialValue: _factorType,
                decoration: const InputDecoration(
                    labelText: '因子类型', helperText: 'VIII：k = 2；IX：k = 1'),
                items: FactorType.values
                    .map((type) => DropdownMenuItem<FactorType>(
                        value: type,
                        child: Text(
                            '${type.label} · k=${type.k.toStringAsFixed(0)}')))
                    .toList(),
                onChanged: _setFactor,
              ),
              const SizedBox(height: 12),
              _FieldGrid(children: <Widget>[
                _NumberInput(
                    controller: _doseController, label: '输入剂量', unit: 'IU'),
                _NumberInput(
                    controller: _weightController, label: '体重', unit: 'kg'),
                _NumberInput(
                    controller: _baselineController,
                    label: '基础值',
                    unit: '%',
                    helperText: '允许为 0 或更高'),
                _NumberInput(
                    controller: _observedController,
                    label: '观测峰值',
                    unit: '%',
                    helperText: '必须大于基础值'),
              ]),
              const SizedBox(height: 16),
              _ActionRow(onCalculate: _calculate, onReset: _reset),
              const SizedBox(height: 14),
              _ErrorSummary(_errors),
            ],
          ),
        ),
        result: _Panel(
          title: '利用率结果',
          icon: Icons.percent_rounded,
          child: _result == null
              ? const _EmptyResult(message: '填写峰值数据后查看 expectedPeak 和 R。')
              : Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: <Widget>[
                    _ResultMetric(
                        label: '预期峰值 expectedPeak',
                        value: _result!.expectedPeak.toStringAsFixed(2)),
                    const SizedBox(height: 10),
                    _ResultMetric(
                        label: '回收/利用率 R',
                        value: _result!.recoveryRatio.toStringAsFixed(4),
                        emphasis: true),
                    const SizedBox(height: 10),
                    _ResultMetric(
                        label: '回收/利用率（百分比）',
                        value: '${_result!.recoveryPct.toStringAsFixed(2)}%'),
                    const SizedBox(height: 18),
                    _Steps(steps: _result!.steps),
                  ],
                ),
        ),
      );
}

// ---------------------------------------------------------------------------
// 4. Multi-injection plan

class _InjectionPlanCalculator extends StatefulWidget {
  const _InjectionPlanCalculator();

  @override
  State<_InjectionPlanCalculator> createState() =>
      _InjectionPlanCalculatorState();
}

class _InjectionPlanCalculatorState extends State<_InjectionPlanCalculator> {
  FactorType _factorType = FactorType.factorVIII;
  final _weightController = TextEditingController(text: '70');
  final _halfLifeController = TextEditingController(text: '12');
  final _totalTimeController = TextEditingController(text: '72');
  final _utilizationController = TextEditingController(text: '200');
  final _baselineController = TextEditingController(text: '0');
  final List<TextEditingController> _expectedControllers =
      <TextEditingController>[];
  int _specification = 250;
  InjectionPlanResult? _result;
  List<String> _errors = <String>[];

  @override
  void initState() {
    super.initState();
    _resizeExpectedControllers(7);
  }

  @override
  void dispose() {
    _weightController.dispose();
    _halfLifeController.dispose();
    _totalTimeController.dispose();
    _utilizationController.dispose();
    _baselineController.dispose();
    for (final controller in _expectedControllers) {
      controller.dispose();
    }
    super.dispose();
  }

  void _resizeExpectedControllers(int count) {
    if (count == _expectedControllers.length) return;
    if (count < _expectedControllers.length) {
      for (var index = _expectedControllers.length - 1;
          index >= count;
          index--) {
        _expectedControllers[index].dispose();
        _expectedControllers.removeAt(index);
      }
    } else {
      for (var index = _expectedControllers.length; index < count; index++) {
        _expectedControllers.add(TextEditingController(text: '1'));
      }
    }
  }

  void _setFactor(FactorType? value) {
    if (value == null) return;
    setState(() {
      _factorType = value;
      _halfLifeController.text = value.defaultIntervalHours.toStringAsFixed(0);
      _utilizationController.text =
          value.defaultUtilizationPct.toStringAsFixed(0);
      _result = null;
      _errors = <String>[];
    });
  }

  void _calculate() {
    final errors = <String>[];
    final weight = _readNumber(_weightController, '体重 ', errors);
    final halfLife = _readNumber(_halfLifeController, '半衰期 ', errors);
    final totalTime = _readNumber(_totalTimeController, '治疗总时长 ', errors);
    final utilization = _readNumber(_utilizationController, '利用率 ', errors);
    final baseline = _readNumber(_baselineController, '初始基础值 ', errors);
    if (weight == null ||
        halfLife == null ||
        totalTime == null ||
        utilization == null ||
        baseline == null) {
      setState(() {
        _errors = errors;
        _result = null;
      });
      return;
    }
    if (weight <= 0 || halfLife <= 0 || totalTime <= 0) {
      // The pure calculation function will provide the complete messages; do
      // not try to derive a row count from invalid numbers.
      try {
        calculateInjectionPlan(InjectionPlanInput(
            totalTimeHours: totalTime,
            halfLifeHours: halfLife,
            weightKg: weight,
            utilizationPct: utilization,
            initialBaseline: baseline,
            expectedLevels: <double>[],
            specificationIu: _specification));
      } on CalculationInputException catch (error) {
        setState(() {
          _errors = error.messages;
          _result = null;
        });
      }
      return;
    }
    final count = (totalTime / halfLife).ceil() + 1;
    if (count > 200) {
      setState(() {
        _errors = <String>['当前参数会生成 $count 行，页面最多支持 200 行；请检查总时长或半衰期。'];
        _result = null;
      });
      return;
    }
    _resizeExpectedControllers(count);
    final expectedLevels = <double>[];
    for (var index = 0; index < count; index++) {
      final expected = _readNumber(
          _expectedControllers[index], '第 ${index + 1} 次目标预期值 ', errors);
      if (expected != null) expectedLevels.add(expected);
    }
    if (errors.isNotEmpty || expectedLevels.length != count) {
      setState(() {
        _errors = errors;
        _result = null;
      });
      return;
    }
    try {
      final result = calculateInjectionPlan(InjectionPlanInput(
          totalTimeHours: totalTime,
          halfLifeHours: halfLife,
          weightKg: weight,
          utilizationPct: utilization,
          initialBaseline: baseline,
          expectedLevels: expectedLevels,
          specificationIu: _specification));
      setState(() {
        _errors = <String>[];
        _result = result;
      });
    } on CalculationInputException catch (error) {
      setState(() {
        _errors = error.messages;
        _result = null;
      });
    }
  }

  void _reset() {
    _resizeExpectedControllers(7);
    for (final controller in _expectedControllers) {
      controller.text = '1';
    }
    setState(() {
      _factorType = FactorType.factorVIII;
      _weightController.text = '70';
      _halfLifeController.text = '12';
      _totalTimeController.text = '72';
      _utilizationController.text = '200';
      _baselineController.text = '0';
      _specification = 250;
      _errors = <String>[];
      _result = null;
    });
  }

  Widget _expectedFields() => Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Row(
            children: <Widget>[
              Expanded(
                  child: Text('每次目标预期值（共 ${_expectedControllers.length} 次）',
                      style: const TextStyle(fontWeight: FontWeight.w700))),
              TextButton(
                  onPressed: () => setState(() => _expectedControllers
                      .forEach((controller) => controller.text = '1')),
                  child: const Text('全部设为 1')),
            ],
          ),
          const SizedBox(height: 8),
          ...List<Widget>.generate(
            _expectedControllers.length,
            (index) => Padding(
              padding: const EdgeInsets.only(bottom: 10),
              child: _NumberInput(
                  controller: _expectedControllers[index],
                  label: '第 ${index + 1} 次目标预期值',
                  unit: '%'),
            ),
          ),
        ],
      );

  Widget _resultTable(BuildContext context) {
    final result = _result!;
    return SingleChildScrollView(
      scrollDirection: Axis.horizontal,
      child: DataTable(
        columnSpacing: 20,
        headingRowColor: WidgetStatePropertyAll(
            Theme.of(context).colorScheme.primaryContainer),
        columns: const <DataColumn>[
          DataColumn(label: Text('次序')),
          DataColumn(label: Text('时间')),
          DataColumn(label: Text('基础值')),
          DataColumn(label: Text('预期值')),
          DataColumn(label: Text('理论剂量')),
          DataColumn(label: Text('实际剂量')),
          DataColumn(label: Text('下一基础值')),
          DataColumn(label: Text('状态')),
        ],
        rows: result.rows
            .map(
              (row) => DataRow(
                cells: <DataCell>[
                  DataCell(Text('第 ${row.index + 1} 次')),
                  DataCell(Text('${row.timeHours.toStringAsFixed(1)} h')),
                  DataCell(Text(row.baseline.toStringAsFixed(2))),
                  DataCell(Text(row.expected.toStringAsFixed(2))),
                  DataCell(Text(row.expectedDose.toStringAsFixed(2))),
                  DataCell(Text('${row.actualDose} IU',
                      style: const TextStyle(fontWeight: FontWeight.w800))),
                  DataCell(Text(row.nextBaseline.toStringAsFixed(2))),
                  DataCell(Text(row.requiresInjection ? '需注射' : '无需注射',
                      style: TextStyle(
                          color: row.requiresInjection
                              ? Colors.teal.shade700
                              : Colors.black54))),
                ],
              ),
            )
            .toList(),
      ),
    );
  }

  @override
  Widget build(BuildContext context) => _CalculatorScaffold(
        title: '多次注射计划',
        description: '按总时长生成注射次数，逐行计算理论剂量、药品规格向上取整后的实际剂量，并推算下一次基础值。',
        input: _Panel(
          title: '计划参数',
          icon: Icons.calendar_month_rounded,
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              DropdownButtonFormField<FactorType>(
                key: ValueKey<FactorType>(_factorType),
                initialValue: _factorType,
                decoration: const InputDecoration(
                    labelText: '因子类型', helperText: '仅用于带入常用间隔与利用率默认值'),
                items: FactorType.values
                    .map((type) => DropdownMenuItem<FactorType>(
                        value: type,
                        child: Text(
                            '${type.label} · 默认 ${type.defaultIntervalHours.toStringAsFixed(0)} h / ${type.defaultUtilizationPct.toStringAsFixed(0)}%')))
                    .toList(),
                onChanged: _setFactor,
              ),
              const SizedBox(height: 12),
              _FieldGrid(children: <Widget>[
                _NumberInput(
                    controller: _weightController, label: '体重', unit: 'kg'),
                _NumberInput(
                    controller: _halfLifeController, label: '半衰期', unit: '小时'),
                _NumberInput(
                    controller: _totalTimeController,
                    label: '治疗总时长',
                    unit: '小时'),
                _NumberInput(
                    controller: _utilizationController,
                    label: '利用率',
                    unit: '%'),
                _NumberInput(
                    controller: _baselineController, label: '初始基础值', unit: '%'),
                DropdownButtonFormField<int>(
                  key: ValueKey<int>(_specification),
                  initialValue: _specification,
                  decoration: const InputDecoration(
                      labelText: '药品规格',
                      suffixText: 'IU',
                      helperText: '实际剂量按该规格向上取整'),
                  items: availableProductSpecificationsIu
                      .map((spec) => DropdownMenuItem<int>(
                          value: spec, child: Text('$spec IU')))
                      .toList(),
                  onChanged: (value) => setState(() {
                    if (value != null) _specification = value;
                    _result = null;
                  }),
                ),
              ]),
              const SizedBox(height: 16),
              _expectedFields(),
              const SizedBox(height: 8),
              _ActionRow(onCalculate: _calculate, onReset: _reset),
              const SizedBox(height: 14),
              _ErrorSummary(_errors),
            ],
          ),
        ),
        result: _Panel(
          title: '注射表与统计',
          icon: Icons.table_chart_rounded,
          child: _result == null
              ? const _EmptyResult(message: '填写目标预期值后生成横向可滚动的注射计划表。')
              : Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: <Widget>[
                    Wrap(
                      spacing: 10,
                      runSpacing: 10,
                      children: <Widget>[
                        _StatCard(label: '计划次数', value: '${_result!.count}'),
                        _StatCard(
                            label: '需注射次数',
                            value: '${_result!.injectionCount}'),
                        _StatCard(
                            label: '总实际剂量',
                            value: '${_result!.totalActualDose} IU'),
                        _StatCard(
                            label: '平均实际剂量',
                            value:
                                '${_result!.averageActualDose.toStringAsFixed(1)} IU'),
                      ],
                    ),
                    const SizedBox(height: 16),
                    _resultTable(context),
                    const SizedBox(height: 18),
                    _Steps(steps: _result!.steps),
                  ],
                ),
        ),
      );
}

class _StatCard extends StatelessWidget {
  const _StatCard({required this.label, required this.value});

  final String label;
  final String value;

  @override
  Widget build(BuildContext context) => Container(
        constraints: const BoxConstraints(minWidth: 130),
        padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
        decoration: BoxDecoration(
            color: Theme.of(context).colorScheme.primaryContainer,
            borderRadius: BorderRadius.circular(14)),
        child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Text(label,
                  style: const TextStyle(fontSize: 12, color: Colors.black54)),
              const SizedBox(height: 5),
              Text(value, style: const TextStyle(fontWeight: FontWeight.w900))
            ]),
      );
}

class _EmptyResult extends StatelessWidget {
  const _EmptyResult({required this.message});

  final String message;

  @override
  Widget build(BuildContext context) => Container(
        width: double.infinity,
        padding: const EdgeInsets.symmetric(horizontal: 18, vertical: 28),
        decoration: BoxDecoration(
            color: Theme.of(context)
                .colorScheme
                .surfaceContainerHighest
                .withAlpha(90),
            borderRadius: BorderRadius.circular(16)),
        child: Column(
          children: <Widget>[
            Icon(Icons.auto_graph_rounded,
                size: 34, color: Theme.of(context).colorScheme.primary),
            const SizedBox(height: 10),
            Text(message,
                textAlign: TextAlign.center,
                style: const TextStyle(color: Colors.black54, height: 1.45)),
          ],
        ),
      );
}
