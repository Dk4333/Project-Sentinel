import { memo, useEffect, useRef } from 'react';

/**
 * StatsPanel — Numeric metrics display with animated counters.
 *
 * Uses useRef + imperative DOM updates for high-frequency counter values.
 * React only re-renders when the active route text changes.
 */
const StatsPanel = memo(function StatsPanel({ subscribe }) {
  const totalRef = useRef(null);
  const rpsRef = useRef(null);
  const avgLatRef = useRef(null);
  const p99LatRef = useRef(null);
  const successRateRef = useRef(null);
  const routeRef = useRef(null);
  const routeCardRef = useRef(null);

  useEffect(() => {
    const unsubscribe = subscribe((data) => {
      // Imperative DOM updates — no React re-renders
      if (totalRef.current) {
        totalRef.current.textContent = formatNumber(data.total || 0);
      }
      if (rpsRef.current) {
        rpsRef.current.textContent = (data.rps || 0).toFixed(1);
      }
      if (avgLatRef.current) {
        avgLatRef.current.textContent = (data.avg_latency_ms || 0).toFixed(1) + 'ms';
      }
      if (p99LatRef.current) {
        p99LatRef.current.textContent = (data.p99_latency_ms || 0).toFixed(1) + 'ms';
      }
      if (successRateRef.current) {
        const total = (data.primary_ok || 0) + (data.primary_fail || 0) + (data.fallback || 0);
        const success = (data.primary_ok || 0) + (data.fallback || 0);
        const rate = total > 0 ? (success / total * 100).toFixed(1) : '100.0';
        successRateRef.current.textContent = rate + '%';
      }
      if (routeRef.current) {
        const route = data.active_route || 'primary';
        routeRef.current.textContent = route;

        // Update route card classes for color
        if (routeCardRef.current) {
          routeCardRef.current.className = `stat-card stat-card--route stat-card--${route}`;
        }
      }
    });
    return unsubscribe;
  }, [subscribe]);

  return (
    <div className="card">
      <div className="card__title">System Metrics</div>
      <div className="stats-grid">
        <div className="stat-card">
          <div className="stat-card__value" ref={totalRef}>0</div>
          <div className="stat-card__label">Total Requests</div>
        </div>
        <div className="stat-card">
          <div className="stat-card__value" ref={rpsRef}>0.0</div>
          <div className="stat-card__label">Current RPS</div>
        </div>
        <div className="stat-card">
          <div className="stat-card__value" ref={successRateRef}>100.0%</div>
          <div className="stat-card__label">Success Rate</div>
        </div>
        <div className="stat-card">
          <div className="stat-card__value" ref={avgLatRef}>0.0ms</div>
          <div className="stat-card__label">Avg Latency</div>
        </div>
        <div className="stat-card">
          <div className="stat-card__value" ref={p99LatRef}>0.0ms</div>
          <div className="stat-card__label">P99 Latency</div>
        </div>
        <div className="stat-card stat-card--route stat-card--primary" ref={routeCardRef}>
          <div className="stat-card__value" ref={routeRef}>primary</div>
          <div className="stat-card__label">Active Route</div>
        </div>
      </div>
    </div>
  );
});

function formatNumber(n) {
  if (n >= 1000000) return (n / 1000000).toFixed(1) + 'M';
  if (n >= 1000) return (n / 1000).toFixed(1) + 'K';
  return n.toString();
}

export default StatsPanel;
