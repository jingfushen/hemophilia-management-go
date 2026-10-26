import 'dart:math' as math;

/// Calculates factor activity after a number of hours have elapsed.
///
/// The floor is the patient's baseline activity and the ceiling keeps an
/// accidentally large value from making the dashboard look more reassuring
/// than the value reported by the API.
double calculateCurrentActivity({
  required double baseline,
  required double lastActivity,
  required double hoursSinceLastInjection,
  required double halfLife,
}) {
  if (!baseline.isFinite || !lastActivity.isFinite) return 0;
  if (!halfLife.isFinite || halfLife <= 0)
    return baseline.clamp(0, 250).toDouble();
  final hours = math.max(0, hoursSinceLastInjection);
  final decayed = lastActivity * math.pow(2, -hours / halfLife);
  return math.max(baseline, math.min(250, decayed)).toDouble();
}

/// Returns the estimated activity at one through [count] half-lives.
List<double> calculateHalfLifePredictions({
  required double baseline,
  required double lastActivity,
  required double halfLife,
  int count = 6,
}) {
  if (count <= 0) return <double>[];
  if (!halfLife.isFinite || halfLife <= 0) {
    return List<double>.filled(count, baseline.clamp(0, 250).toDouble());
  }
  return List<double>.generate(count, (index) {
    final value = lastActivity * math.pow(2, -(index + 1));
    return math.max(baseline, math.min(250, value)).toDouble();
  });
}

enum ActivityRisk { critical, high, moderate, mild, safe, unknown }

ActivityRisk activityRiskFor(double? activity) {
  if (activity == null || !activity.isFinite) return ActivityRisk.unknown;
  if (activity < 1) return ActivityRisk.critical;
  if (activity < 5) return ActivityRisk.high;
  if (activity < 15) return ActivityRisk.moderate;
  if (activity < 40) return ActivityRisk.mild;
  return ActivityRisk.safe;
}

String activityRiskLabel(double? activity) {
  switch (activityRiskFor(activity)) {
    case ActivityRisk.critical:
      return '严重风险';
    case ActivityRisk.high:
      return '高风险';
    case ActivityRisk.moderate:
      return '中等风险';
    case ActivityRisk.mild:
      return '轻度风险';
    case ActivityRisk.safe:
      return '相对安全';
    case ActivityRisk.unknown:
      return '数据不足';
  }
}

// Short aliases keep the calculation useful to small feature-level tests and
// to callers that prefer the domain wording.
double currentActivity({
  required double baseline,
  required double lastActivity,
  required double hoursSinceLastInjection,
  required double halfLife,
}) =>
    calculateCurrentActivity(
      baseline: baseline,
      lastActivity: lastActivity,
      hoursSinceLastInjection: hoursSinceLastInjection,
      halfLife: halfLife,
    );

List<double> halfLifePredictions({
  required double baseline,
  required double lastActivity,
  required double halfLife,
  int count = 6,
}) =>
    calculateHalfLifePredictions(
      baseline: baseline,
      lastActivity: lastActivity,
      halfLife: halfLife,
      count: count,
    );
