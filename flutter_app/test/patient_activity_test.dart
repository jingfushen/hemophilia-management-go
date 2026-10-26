import 'package:flutter_test/flutter_test.dart';

import 'package:hemophilia_care/features/patient/patient_activity.dart';

void main() {
  group('current activity', () {
    test('falls back to the baseline when there is no half-life', () {
      expect(
        calculateCurrentActivity(
          baseline: 12,
          lastActivity: 100,
          hoursSinceLastInjection: 24,
          halfLife: 0,
        ),
        12,
      );
    });

    test('falls back to the baseline when there is no recorded activity', () {
      expect(
        calculateCurrentActivity(
          baseline: 12,
          lastActivity: 0,
          hoursSinceLastInjection: 24,
          halfLife: 12,
        ),
        12,
      );
    });

    test('decays by one half after one half-life', () {
      expect(
        calculateCurrentActivity(
          baseline: 10,
          lastActivity: 100,
          hoursSinceLastInjection: 12,
          halfLife: 12,
        ),
        50,
      );
    });

    test('caps high activity at 250', () {
      expect(
        calculateCurrentActivity(
          baseline: 5,
          lastActivity: 1000,
          hoursSinceLastInjection: 0,
          halfLife: 12,
        ),
        250,
      );
    });

    test('does not amplify activity for a future timestamp', () {
      expect(
        calculateCurrentActivity(
          baseline: 10,
          lastActivity: 100,
          hoursSinceLastInjection: -12,
          halfLife: 12,
        ),
        100,
      );
    });
  });

  test('predicts one through six half-lives with a baseline floor', () {
    expect(
      calculateHalfLifePredictions(
        baseline: 5,
        lastActivity: 128,
        halfLife: 12,
      ),
      <double>[64, 32, 16, 8, 5, 5],
    );
  });

  group('activity risk boundaries', () {
    test('classifies exact thresholds and values between them', () {
      expect(activityRiskFor(null), ActivityRisk.unknown);
      expect(activityRiskFor(double.nan), ActivityRisk.unknown);
      expect(activityRiskFor(0.99), ActivityRisk.critical);
      expect(activityRiskFor(1), ActivityRisk.high);
      expect(activityRiskFor(4.99), ActivityRisk.high);
      expect(activityRiskFor(5), ActivityRisk.moderate);
      expect(activityRiskFor(14.99), ActivityRisk.moderate);
      expect(activityRiskFor(15), ActivityRisk.mild);
      expect(activityRiskFor(39.99), ActivityRisk.mild);
      expect(activityRiskFor(40), ActivityRisk.safe);
    });

    test('provides the corresponding Chinese labels', () {
      expect(activityRiskLabel(0.5), '严重风险');
      expect(activityRiskLabel(1), '高风险');
      expect(activityRiskLabel(5), '中等风险');
      expect(activityRiskLabel(15), '轻度风险');
      expect(activityRiskLabel(40), '相对安全');
      expect(activityRiskLabel(null), '数据不足');
    });
  });
}
