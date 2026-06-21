import { memo, useEffect, useRef } from 'react';

/**
 * RpsChart — Canvas-based live RPS chart.
 *
 * Draws a filled area chart with gradient showing requests per second
 * over the last 60 seconds. Purely imperative — no React re-renders
 * during chart updates.
 *
 * Uses requestAnimationFrame for smooth rendering.
 */
const RpsChart = memo(function RpsChart({ subscribe }) {
  const canvasRef = useRef(null);
  const dataRef = useRef([]); // Array of { time, rps } — last 60s
  const animFrameRef = useRef(null);
  const maxDataPoints = 120; // ~60s at 2 points/sec (we thin out the data)

  useEffect(() => {
    const unsubscribe = subscribe((data) => {
      const now = Date.now();
      dataRef.current.push({ time: now, rps: data.rps || 0 });

      // Keep last maxDataPoints entries
      if (dataRef.current.length > maxDataPoints) {
        dataRef.current = dataRef.current.slice(-maxDataPoints);
      }
    });
    return unsubscribe;
  }, [subscribe]);

  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas) return;

    const ctx = canvas.getContext('2d');
    let dpr = window.devicePixelRatio || 1;

    function resize() {
      const rect = canvas.parentElement.getBoundingClientRect();
      dpr = window.devicePixelRatio || 1;
      canvas.width = rect.width * dpr;
      canvas.height = rect.height * dpr;
      canvas.style.width = `${rect.width}px`;
      canvas.style.height = `${rect.height}px`;
      ctx.scale(dpr, dpr);
    }

    resize();
    const resizeObserver = new ResizeObserver(resize);
    resizeObserver.observe(canvas.parentElement);

    function draw() {
      const w = canvas.width / dpr;
      const h = canvas.height / dpr;
      const data = dataRef.current;
      const padding = { top: 30, right: 20, bottom: 30, left: 50 };
      const chartW = w - padding.left - padding.right;
      const chartH = h - padding.top - padding.bottom;

      // Clear
      ctx.clearRect(0, 0, w, h);

      // Background
      ctx.fillStyle = '#111827';
      ctx.fillRect(0, 0, w, h);

      // Find max RPS for scale (minimum 10 for visual stability)
      let maxRps = 10;
      for (const d of data) {
        if (d.rps > maxRps) maxRps = d.rps;
      }
      maxRps = Math.ceil(maxRps * 1.2); // 20% headroom

      // Draw grid lines
      ctx.strokeStyle = 'rgba(255, 255, 255, 0.06)';
      ctx.lineWidth = 1;
      const gridLines = 4;
      for (let i = 0; i <= gridLines; i++) {
        const y = padding.top + (chartH / gridLines) * i;
        ctx.beginPath();
        ctx.moveTo(padding.left, y);
        ctx.lineTo(w - padding.right, y);
        ctx.stroke();

        // Label
        const value = Math.round(maxRps - (maxRps / gridLines) * i);
        ctx.fillStyle = '#64748b';
        ctx.font = '11px "JetBrains Mono", monospace';
        ctx.textAlign = 'right';
        ctx.fillText(value.toString(), padding.left - 8, y + 4);
      }

      // Y-axis label
      ctx.save();
      ctx.fillStyle = '#64748b';
      ctx.font = '10px "JetBrains Mono", monospace';
      ctx.textAlign = 'center';
      ctx.translate(12, padding.top + chartH / 2);
      ctx.rotate(-Math.PI / 2);
      ctx.fillText('RPS', 0, 0);
      ctx.restore();

      if (data.length < 2) {
        // Not enough data — show placeholder text
        ctx.fillStyle = '#64748b';
        ctx.font = '13px "Inter", sans-serif';
        ctx.textAlign = 'center';
        ctx.fillText('Waiting for data...', w / 2, h / 2);
        animFrameRef.current = requestAnimationFrame(draw);
        return;
      }

      // Draw area chart
      const xStep = chartW / (maxDataPoints - 1);

      // Build path
      ctx.beginPath();
      const startIdx = Math.max(0, data.length - maxDataPoints);
      const visibleData = data.slice(startIdx);
      const xOffset = maxDataPoints - visibleData.length;

      for (let i = 0; i < visibleData.length; i++) {
        const x = padding.left + (xOffset + i) * xStep;
        const y = padding.top + chartH - (visibleData[i].rps / maxRps) * chartH;

        if (i === 0) ctx.moveTo(x, y);
        else ctx.lineTo(x, y);
      }

      // Close path for fill
      const lastX = padding.left + (xOffset + visibleData.length - 1) * xStep;
      ctx.lineTo(lastX, padding.top + chartH);
      ctx.lineTo(padding.left + xOffset * xStep, padding.top + chartH);
      ctx.closePath();

      // Gradient fill
      const gradient = ctx.createLinearGradient(0, padding.top, 0, padding.top + chartH);
      gradient.addColorStop(0, 'rgba(0, 240, 255, 0.3)');
      gradient.addColorStop(1, 'rgba(0, 240, 255, 0.02)');
      ctx.fillStyle = gradient;
      ctx.fill();

      // Draw line on top
      ctx.beginPath();
      for (let i = 0; i < visibleData.length; i++) {
        const x = padding.left + (xOffset + i) * xStep;
        const y = padding.top + chartH - (visibleData[i].rps / maxRps) * chartH;

        if (i === 0) ctx.moveTo(x, y);
        else ctx.lineTo(x, y);
      }
      ctx.strokeStyle = '#00f0ff';
      ctx.lineWidth = 2;
      ctx.shadowColor = 'rgba(0, 240, 255, 0.5)';
      ctx.shadowBlur = 6;
      ctx.stroke();
      ctx.shadowBlur = 0;

      // Current RPS value overlay
      const currentRps = visibleData[visibleData.length - 1]?.rps || 0;
      ctx.fillStyle = '#00f0ff';
      ctx.font = 'bold 24px "JetBrains Mono", monospace';
      ctx.textAlign = 'right';
      ctx.shadowColor = 'rgba(0, 240, 255, 0.3)';
      ctx.shadowBlur = 10;
      ctx.fillText(`${currentRps.toFixed(1)}`, w - padding.right, padding.top - 6);
      ctx.shadowBlur = 0;

      ctx.fillStyle = '#64748b';
      ctx.font = '10px "JetBrains Mono", monospace';
      ctx.fillText('req/s', w - padding.right, padding.top + 8);

      animFrameRef.current = requestAnimationFrame(draw);
    }

    animFrameRef.current = requestAnimationFrame(draw);

    return () => {
      if (animFrameRef.current) {
        cancelAnimationFrame(animFrameRef.current);
      }
      resizeObserver.disconnect();
    };
  }, []);

  return (
    <div className="card">
      <div className="card__title">Requests Per Second</div>
      <div className="rps-chart">
        <canvas ref={canvasRef} />
      </div>
    </div>
  );
});

export default RpsChart;
