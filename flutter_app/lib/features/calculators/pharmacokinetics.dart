/// Pure Dart models and calculations used by the public pharmacokinetics
/// calculators.
///
/// This file deliberately has no Flutter imports so that the formulae can be
/// tested on the Dart VM (or reused by another client) independently of the
/// calculator page.
import 'dart:math' as math;

const List<int> availableProductSpecificationsIu = <int>[200, 250, 500, 1000];

enum FactorType { factorVIII, factorIX }

extension FactorTypeDetails on FactorType {
  String get label =>
      this == FactorType.factorVIII ? 'VIII 因子（甲型）' : 'IX 因子（乙型）';

  double get k => this == FactorType.factorVIII ? 2 : 1;

  /// Common starting interval for the public calculator. Always confirm the
  /// patient's measured half-life and the prescribed interval with a clinician.
  double get defaultIntervalHours => this == FactorType.factorVIII ? 12 : 24;

  double get defaultUtilizationPct => this == FactorType.factorVIII ? 200 : 100;
}

class CalculationInputException implements Exception {
  CalculationInputException(this.messages);

  final List<String> messages;

  @override
  String toString() => messages.join('；');
}

class CalculationStep {
  const CalculationStep({required this.title, required this.expression});

  final String title;
  final String expression;
}

double _log10(double value) => math.log(value) / math.ln10;

bool _isFinitePositive(double value) => value.isFinite && value > 0;

// ---------------------------------------------------------------------------
// Two-point half-life

class TwoPointHalfLifeInput {
  const TwoPointHalfLifeInput(
      {required this.deltaTime, required this.netA1, required this.netA2});

  final double deltaTime;
  final double netA1;
  final double netA2;
}

class TwoPointHalfLifeResult {
  const TwoPointHalfLifeResult(
      {required this.ratio, required this.halfLife, required this.steps});

  final double ratio;
  final double halfLife;
  final List<CalculationStep> steps;
}

List<String> validateTwoPointHalfLife(TwoPointHalfLifeInput input) {
  final errors = <String>[];
  if (!_isFinitePositive(input.deltaTime)) errors.add('时间间隔 Δt 必须是大于 0 的数字。');
  if (!_isFinitePositive(input.netA1)) errors.add('第一点净活性 netA1 必须是大于 0 的数字。');
  if (!_isFinitePositive(input.netA2)) errors.add('第二点净活性 netA2 必须是大于 0 的数字。');
  if (input.netA1.isFinite &&
      input.netA2.isFinite &&
      input.netA1 > 0 &&
      input.netA2 > 0) {
    if (input.netA2 >= input.netA1) errors.add('第二点净活性应小于第一点净活性，才能表示衰减。');
  }
  return errors;
}

TwoPointHalfLifeResult calculateTwoPointHalfLife(TwoPointHalfLifeInput input) {
  final errors = validateTwoPointHalfLife(input);
  if (errors.isNotEmpty) throw CalculationInputException(errors);

  final ratio = input.netA1 / input.netA2;
  final halfLife = -input.deltaTime * _log10(0.5) / _log10(ratio);
  if (!halfLife.isFinite || halfLife <= 0) {
    throw CalculationInputException(<String>['输入导致无法得到有效的半衰期，请检查两点活性值。']);
  }
  return TwoPointHalfLifeResult(
    ratio: ratio,
    halfLife: halfLife,
    steps: <CalculationStep>[
      CalculationStep(
          title: '1. 计算活性比',
          expression: 'ratio = netA1 ÷ netA2 = ${_fmt(ratio)}'),
      CalculationStep(
          title: '2. 代入半衰期公式',
          expression: 'T½ = −Δt × log10(0.5) ÷ log10(ratio)'),
      CalculationStep(title: '3. 结果', expression: 'T½ = ${_fmt(halfLife)} 小时'),
    ],
  );
}

// ---------------------------------------------------------------------------
// Personalised dose

class PersonalizedDoseInput {
  const PersonalizedDoseInput({
    required this.weightKg,
    required this.halfLifeHours,
    required this.intervalHours,
    required this.targetTrough,
    required this.utilizationPct,
    required this.recovery,
  });

  final double weightKg;
  final double halfLifeHours;
  final double intervalHours;

  /// Target trough activity, expressed in the same percentage/activity unit
  /// used by the clinical protocol (for example, 1 means 1%).
  final double targetTrough;
  final double utilizationPct;

  /// R in the maintenance-dose formula. It is a positive recovery factor.
  final double recovery;
}

class PersonalizedDoseResult {
  const PersonalizedDoseResult({
    required this.halfLifeCount,
    required this.firstDoseRaw,
    required this.firstDoseIu,
    required this.maintenanceDoseRaw,
    required this.maintenanceDoseIu,
    required this.steps,
  });

  final double halfLifeCount;
  final double firstDoseRaw;
  final int firstDoseIu;
  final double maintenanceDoseRaw;
  final int maintenanceDoseIu;
  final List<CalculationStep> steps;
}

List<String> validatePersonalizedDose(PersonalizedDoseInput input) {
  final errors = <String>[];
  if (!_isFinitePositive(input.weightKg)) errors.add('体重必须是大于 0 的数字。');
  if (!_isFinitePositive(input.halfLifeHours)) errors.add('半衰期必须是大于 0 的数字。');
  if (!_isFinitePositive(input.intervalHours)) errors.add('给药间隔必须是大于 0 的数字。');
  if (!_isFinitePositive(input.targetTrough)) errors.add('目标谷浓度必须是大于 0 的数字。');
  if (!_isFinitePositive(input.utilizationPct)) errors.add('利用率必须是大于 0 的数字。');
  if (!_isFinitePositive(input.recovery)) errors.add('回收率 R 必须是大于 0 的数字。');
  return errors;
}

PersonalizedDoseResult calculatePersonalizedDose(PersonalizedDoseInput input) {
  final errors = validatePersonalizedDose(input);
  if (errors.isNotEmpty) throw CalculationInputException(errors);

  final halfLifeCount = input.intervalHours / input.halfLifeHours;
  final utilizationRatio = input.utilizationPct / 100;
  final firstDoseRaw = input.targetTrough *
      math.pow(2, halfLifeCount).toDouble() *
      input.weightKg /
      utilizationRatio;
  final maintenanceDoseRaw =
      firstDoseRaw - (1 * input.weightKg / input.recovery);
  if (!firstDoseRaw.isFinite || !maintenanceDoseRaw.isFinite) {
    throw CalculationInputException(<String>['输入导致剂量结果溢出，请检查数值范围。']);
  }
  return PersonalizedDoseResult(
    halfLifeCount: halfLifeCount,
    firstDoseRaw: firstDoseRaw,
    firstDoseIu: firstDoseRaw.round(),
    maintenanceDoseRaw: maintenanceDoseRaw,
    maintenanceDoseIu: maintenanceDoseRaw.round(),
    steps: <CalculationStep>[
      CalculationStep(
          title: '1. 计算半衰期次数',
          expression: 'n = interval ÷ halfLife = ${_fmt(halfLifeCount)}'),
      CalculationStep(
          title: '2. 计算首次剂量',
          expression:
              '首次 = targetTrough × 2ⁿ × weight ÷ (utilizationPct ÷ 100) = ${_fmt(firstDoseRaw)} IU'),
      CalculationStep(
          title: '3. 计算维持剂量',
          expression:
              '维持 = 首次 − (1 × weight ÷ R) = ${_fmt(maintenanceDoseRaw)} IU'),
      CalculationStep(
          title: '4. 规格取整',
          expression:
              '首次约 ${firstDoseRaw.round()} IU；维持约 ${maintenanceDoseRaw.round()} IU'),
    ],
  );
}

// ---------------------------------------------------------------------------
// Recovery/utilization

class UtilizationInput {
  const UtilizationInput({
    required this.factorType,
    required this.doseIu,
    required this.weightKg,
    required this.baseline,
    required this.observedPeak,
  });

  final FactorType factorType;
  final double doseIu;
  final double weightKg;
  final double baseline;
  final double observedPeak;
}

class UtilizationResult {
  const UtilizationResult(
      {required this.expectedPeak,
      required this.recoveryRatio,
      required this.recoveryPct,
      required this.steps});

  final double expectedPeak;
  final double recoveryRatio;
  final double recoveryPct;
  final List<CalculationStep> steps;
}

List<String> validateUtilization(UtilizationInput input) {
  final errors = <String>[];
  if (!_isFinitePositive(input.doseIu)) errors.add('输入剂量必须是大于 0 的数字。');
  if (!_isFinitePositive(input.weightKg)) errors.add('体重必须是大于 0 的数字。');
  if (!input.baseline.isFinite || input.baseline < 0) errors.add('基础值不能为负数。');
  if (!input.observedPeak.isFinite) errors.add('观测峰值必须是有效数字。');
  if (input.baseline.isFinite &&
      input.observedPeak.isFinite &&
      input.observedPeak <= input.baseline) {
    errors.add('观测峰值必须大于基础值，分母（observedPeak − baseline）才有效。');
  }
  return errors;
}

UtilizationResult calculateUtilization(UtilizationInput input) {
  final errors = validateUtilization(input);
  if (errors.isNotEmpty) throw CalculationInputException(errors);

  final expectedPeak =
      input.doseIu * input.factorType.k / input.weightKg + input.baseline;
  final recoveryRatio =
      (expectedPeak - input.baseline) / (input.observedPeak - input.baseline);
  final recoveryPct = recoveryRatio * 100;
  if (!recoveryRatio.isFinite || recoveryRatio <= 0) {
    throw CalculationInputException(<String>['输入导致无法得到有效的利用率。']);
  }
  return UtilizationResult(
    expectedPeak: expectedPeak,
    recoveryRatio: recoveryRatio,
    recoveryPct: recoveryPct,
    steps: <CalculationStep>[
      CalculationStep(
          title: '1. 计算预期峰值',
          expression:
              'expectedPeak = dose × k ÷ weight + baseline = ${_fmt(expectedPeak)}'),
      CalculationStep(
          title: '2. 计算回收/利用率 R',
          expression:
              'R = (expectedPeak − baseline) ÷ (observedPeak − baseline) = ${_fmt(recoveryRatio)}'),
      CalculationStep(
          title: '3. 换算百分比', expression: 'R × 100 = ${_fmt(recoveryPct)}%'),
    ],
  );
}

// ---------------------------------------------------------------------------
// Multi-injection plan

class InjectionPlanInput {
  const InjectionPlanInput({
    required this.totalTimeHours,
    required this.halfLifeHours,
    required this.weightKg,
    required this.utilizationPct,
    required this.initialBaseline,
    required this.expectedLevels,
    this.specificationIu = 250,
  });

  final double totalTimeHours;
  final double halfLifeHours;
  final double weightKg;
  final double utilizationPct;
  final double initialBaseline;

  /// One target expected level for every generated injection row.
  final List<double> expectedLevels;
  final int specificationIu;
}

class InjectionPlanRow {
  const InjectionPlanRow({
    required this.index,
    required this.timeHours,
    required this.baseline,
    required this.expected,
    required this.expectedDose,
    required this.actualDose,
    required this.nextBaseline,
  });

  final int index;
  final double timeHours;
  final double baseline;
  final double expected;
  final double expectedDose;
  final int actualDose;
  final double nextBaseline;

  bool get requiresInjection => actualDose > 0;
}

class InjectionPlanResult {
  const InjectionPlanResult(
      {required this.count,
      required this.injectionCount,
      required this.rows,
      required this.totalActualDose,
      required this.averageActualDose,
      required this.steps});

  /// Number of generated rows, including the first planned observation.
  final int count;

  /// Number of rows whose rounded actual dose is greater than zero.
  final int injectionCount;
  final List<InjectionPlanRow> rows;
  final int totalActualDose;
  final double averageActualDose;
  final List<CalculationStep> steps;
}

List<String> validateInjectionPlan(InjectionPlanInput input) {
  final errors = <String>[];
  if (!_isFinitePositive(input.totalTimeHours)) errors.add('治疗总时长必须是大于 0 的数字。');
  if (!_isFinitePositive(input.halfLifeHours)) errors.add('半衰期必须是大于 0 的数字。');
  if (!_isFinitePositive(input.weightKg)) errors.add('体重必须是大于 0 的数字。');
  if (!_isFinitePositive(input.utilizationPct)) errors.add('利用率必须是大于 0 的数字。');
  if (!input.initialBaseline.isFinite || input.initialBaseline < 0)
    errors.add('初始基础值不能为负数。');
  if (!availableProductSpecificationsIu.contains(input.specificationIu))
    errors.add('药品规格必须为 200、250、500 或 1000 IU。');

  if (input.totalTimeHours.isFinite &&
      input.totalTimeHours > 0 &&
      input.halfLifeHours.isFinite &&
      input.halfLifeHours > 0) {
    final expectedCount =
        (input.totalTimeHours / input.halfLifeHours).ceil() + 1;
    if (input.expectedLevels.length != expectedCount) {
      errors.add('目标值数量应为 $expectedCount 个（注射次数 = ceil(总时长 ÷ 半衰期) + 1）。');
    }
  }
  for (var index = 0; index < input.expectedLevels.length; index++) {
    final value = input.expectedLevels[index];
    if (!value.isFinite || value < 0)
      errors.add('第 ${index + 1} 个目标预期值必须是大于等于 0 的数字。');
  }
  return errors;
}

InjectionPlanResult calculateInjectionPlan(InjectionPlanInput input) {
  final errors = validateInjectionPlan(input);
  if (errors.isNotEmpty) throw CalculationInputException(errors);

  final count = (input.totalTimeHours / input.halfLifeHours).ceil() + 1;
  final utilizationRatio = input.utilizationPct / 100;
  var baseline = input.initialBaseline;
  final rows = <InjectionPlanRow>[];
  for (var index = 0; index < count; index++) {
    final expected = input.expectedLevels[index];
    final expectedDose = expected > baseline
        ? (expected - baseline) * input.weightKg / utilizationRatio
        : 0.0;
    final actualDose = expectedDose > 0
        ? (expectedDose / input.specificationIu).ceil() * input.specificationIu
        : 0;
    final nextBaseline = math
        .max(
            0,
            (expected +
                    (actualDose - expectedDose) /
                        input.weightKg *
                        utilizationRatio) /
                2)
        .toDouble();
    rows.add(
      InjectionPlanRow(
        index: index,
        timeHours: index * input.halfLifeHours,
        baseline: baseline,
        expected: expected,
        expectedDose: expectedDose,
        actualDose: actualDose,
        nextBaseline: nextBaseline,
      ),
    );
    baseline = nextBaseline;
  }
  final totalActualDose = rows.fold<int>(0, (sum, row) => sum + row.actualDose);
  final injectionCount = rows.where((row) => row.actualDose > 0).length;
  final averageActualDose =
      injectionCount == 0 ? 0.0 : totalActualDose / injectionCount;
  return InjectionPlanResult(
    count: count,
    injectionCount: injectionCount,
    rows: rows,
    totalActualDose: totalActualDose,
    averageActualDose: averageActualDose,
    steps: <CalculationStep>[
      CalculationStep(
          title: '1. 计算注射次数',
          expression: '次数 = ceil(totalTime ÷ halfLife) + 1 = $count'),
      CalculationStep(
          title: '2. 计算理论剂量',
          expression:
              'expectedDose = (expected − base) × weight ÷ (utilizationPct ÷ 100)，仅在 expected > base 时注射'),
      CalculationStep(
          title: '3. 对齐药品规格',
          expression:
              'actual = ceil(expectedDose ÷ ${input.specificationIu}) × ${input.specificationIu} IU'),
      CalculationStep(
          title: '4. 推算下一基础值',
          expression:
              'nextBase = max(0, (currentExpected + (actual − expectedDose) ÷ weight × (utilizationPct ÷ 100)) ÷ 2)'),
    ],
  );
}

String _fmt(double value) {
  if (!value.isFinite) return value.toString();
  if (value.abs() >= 1000 || (value != 0 && value.abs() < 0.01))
    return value.toStringAsFixed(3);
  return value.toStringAsFixed(2).replaceFirst(RegExp(r'\.00$'), '');
}
