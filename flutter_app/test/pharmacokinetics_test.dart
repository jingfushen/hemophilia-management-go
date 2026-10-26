import 'package:flutter_test/flutter_test.dart';

import 'package:hemophilia_care/features/calculators/pharmacokinetics.dart';

void main() {
  group('two-point half-life', () {
    test('calculates a 12 hour half-life from a 12 hour two-point decay', () {
      final result = calculateTwoPointHalfLife(
        const TwoPointHalfLifeInput(
          deltaTime: 12,
          netA1: 100,
          netA2: 50,
        ),
      );

      expect(result.ratio, closeTo(2, 1e-12));
      expect(result.halfLife, closeTo(12, 1e-12));
      expect(result.steps, hasLength(3));
    });
  });

  group('personalized dose', () {
    test('uses individual half-life, interval, weight and utilization', () {
      final result = calculatePersonalizedDose(
        const PersonalizedDoseInput(
          weightKg: 70,
          halfLifeHours: 12,
          intervalHours: 24,
          targetTrough: 1,
          utilizationPct: 200,
          recovery: 2,
        ),
      );

      expect(result.halfLifeCount, 2);
      expect(result.firstDoseRaw, 140);
      expect(result.firstDoseIu, 140);
      expect(result.maintenanceDoseRaw, 105);
      expect(result.maintenanceDoseIu, 105);
    });
  });

  group('factor utilization', () {
    test('applies the distinct VIII and IX utilization constants', () {
      final input = (FactorType factorType) => UtilizationInput(
            factorType: factorType,
            doseIu: 1000,
            weightKg: 50,
            baseline: 10,
            observedPeak: 90,
          );

      final factorViii = calculateUtilization(input(FactorType.factorVIII));
      final factorIx = calculateUtilization(input(FactorType.factorIX));

      expect(factorViii.expectedPeak, 50);
      expect(factorViii.recoveryRatio, 0.5);
      expect(factorViii.recoveryPct, 50);
      expect(factorIx.expectedPeak, 30);
      expect(factorIx.recoveryRatio, 0.25);
      expect(factorIx.recoveryPct, 25);
    });

    test('rejects an observed peak at or below baseline', () {
      final input = const UtilizationInput(
        factorType: FactorType.factorVIII,
        doseIu: 500,
        weightKg: 60,
        baseline: 20,
        observedPeak: 20,
      );

      expect(validateUtilization(input), isNotEmpty);
      expect(
        () => calculateUtilization(input),
        throwsA(isA<CalculationInputException>()),
      );
    });
  });

  group('multi-injection plan', () {
    test('rounds doses up to the product specification and carries baselines',
        () {
      final result = calculateInjectionPlan(
        const InjectionPlanInput(
          totalTimeHours: 24,
          halfLifeHours: 10,
          weightKg: 50,
          utilizationPct: 100,
          initialBaseline: 10,
          expectedLevels: <double>[40, 80.1, 30, 20],
          specificationIu: 250,
        ),
      );

      // ceil(24 / 10) + 1 includes the initial observation row.
      expect(result.count, 4);
      expect(result.injectionCount, 3);
      expect(result.rows.map((row) => row.timeHours), <double>[0, 10, 20, 30]);

      expect(result.rows[0].expectedDose, 1500);
      expect(result.rows[0].actualDose, 1500);
      expect(result.rows[0].nextBaseline, 20);

      // 3005 IU is aligned upward to 3250 IU, rather than rounded down.
      expect(result.rows[1].baseline, 20);
      expect(result.rows[1].expectedDose, closeTo(3005, 1e-12));
      expect(result.rows[1].actualDose, 3250);
      expect(result.rows[1].nextBaseline, closeTo(42.5, 1e-12));

      expect(result.rows[2].baseline, closeTo(42.5, 1e-12));
      expect(result.rows[2].actualDose, 0);
      expect(result.rows[2].nextBaseline, 15);
      expect(result.rows[3].actualDose, 250);
      expect(result.rows[3].nextBaseline, 10);
      expect(result.totalActualDose, 5000);
      expect(result.averageActualDose, closeTo(5000 / 3, 1e-12));
    });
  });
}
