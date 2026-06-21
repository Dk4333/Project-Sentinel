import { memo, useEffect, useRef } from 'react';

/**
 * TrafficFlow — Animated SVG traffic flow diagram.
 *
 * Shows: Client → Sentinel → Primary API / Secondary API
 * Animated particles flow along the active path.
 *
 * Uses requestAnimationFrame for smooth particle animation.
 * Only subscribes to data for route changes — particles are
 * animated imperatively without React re-renders.
 */
const TrafficFlow = memo(function TrafficFlow({ subscribe }) {
  const svgRef = useRef(null);
  const activeRouteRef = useRef('primary');
  const circuitStateRef = useRef('closed');
  const particlesRef = useRef([]);
  const animFrameRef = useRef(null);
  const lastSpawnRef = useRef(0);

  // Path coordinates
  const paths = {
    clientToSentinel: { x1: 80, y1: 100, x2: 320, y2: 100 },
    sentinelToPrimary: { x1: 450, y1: 100, x2: 700, y2: 60 },
    sentinelToSecondary: { x1: 450, y1: 100, x2: 700, y2: 140 },
  };

  useEffect(() => {
    const unsubscribe = subscribe((data) => {
      activeRouteRef.current = data.active_route || 'primary';
      circuitStateRef.current = data.circuit_state || 'closed';
    });
    return unsubscribe;
  }, [subscribe]);

  useEffect(() => {
    const svg = svgRef.current;
    if (!svg) return;

    // Get or create particle group
    let particleGroup = svg.querySelector('#particle-group');
    if (!particleGroup) {
      particleGroup = document.createElementNS('http://www.w3.org/2000/svg', 'g');
      particleGroup.id = 'particle-group';
      svg.appendChild(particleGroup);
    }

    function spawnParticle() {
      const route = activeRouteRef.current;
      const cState = circuitStateRef.current;

      // Color based on state
      let color = '#00f0ff'; // cyan for primary
      if (cState === 'open') color = '#ffb347'; // amber for fallback
      else if (cState === 'half_open') color = '#ffb347';

      // Path 1: Client → Sentinel (always)
      const p1 = { ...paths.clientToSentinel, progress: 0, color: '#00f0ff' };

      // Path 2: Sentinel → active upstream
      const targetPath = route === 'primary' ? paths.sentinelToPrimary : paths.sentinelToSecondary;
      const p2 = { ...targetPath, progress: -0.4, color }; // Delayed start

      particlesRef.current.push(p1, p2);
    }

    function animate(timestamp) {
      // Spawn new particle every 300ms
      if (timestamp - lastSpawnRef.current > 300) {
        spawnParticle();
        lastSpawnRef.current = timestamp;
      }

      // Clear old SVG particles
      while (particleGroup.firstChild) {
        particleGroup.removeChild(particleGroup.firstChild);
      }

      // Update and draw particles
      const alive = [];
      for (const p of particlesRef.current) {
        p.progress += 0.015;
        if (p.progress > 1.2) continue; // Remove completed particles
        if (p.progress < 0) {
          alive.push(p);
          continue; // Not yet visible
        }

        const t = Math.min(p.progress, 1);
        const x = p.x1 + (p.x2 - p.x1) * t;
        const y = p.y1 + (p.y2 - p.y1) * t;

        // Calculate opacity (fade in/out at edges)
        let opacity = 1;
        if (t < 0.1) opacity = t / 0.1;
        if (t > 0.9) opacity = (1 - t) / 0.1;

        const circle = document.createElementNS('http://www.w3.org/2000/svg', 'circle');
        circle.setAttribute('cx', x);
        circle.setAttribute('cy', y);
        circle.setAttribute('r', 4);
        circle.setAttribute('fill', p.color);
        circle.setAttribute('opacity', opacity);
        circle.style.filter = `drop-shadow(0 0 6px ${p.color})`;
        particleGroup.appendChild(circle);

        alive.push(p);
      }
      particlesRef.current = alive;

      animFrameRef.current = requestAnimationFrame(animate);
    }

    animFrameRef.current = requestAnimationFrame(animate);

    return () => {
      if (animFrameRef.current) {
        cancelAnimationFrame(animFrameRef.current);
      }
    };
  }, []);

  const route = activeRouteRef.current;
  const cState = circuitStateRef.current;

  // Determine path colors
  const primaryPathActive = cState === 'closed';
  const secondaryPathActive = cState === 'open' || cState === 'half_open';

  return (
    <div className="card">
      <div className="card__title">Traffic Flow</div>
      <div className="traffic-flow">
        <svg ref={svgRef} viewBox="0 0 780 200" preserveAspectRatio="xMidYMid meet">
          {/* Nodes */}
          {/* Client */}
          <rect x="20" y="75" width="120" height="50" rx="8" fill="#1a1f2e" stroke="#64748b" strokeWidth="1.5" />
          <text x="80" y="105" textAnchor="middle" className="traffic-flow__label" fill="#e2e8f0">CLIENT</text>

          {/* Sentinel */}
          <rect x="300" y="70" width="150" height="60" rx="8" fill="#1a1f2e" stroke="#00f0ff" strokeWidth="1.5"
                style={{ filter: 'drop-shadow(0 0 8px rgba(0, 240, 255, 0.2))' }} />
          <text x="375" y="95" textAnchor="middle" className="traffic-flow__label" fill="#00f0ff">SENTINEL</text>
          <text x="375" y="115" textAnchor="middle" className="traffic-flow__label" fill="#64748b" style={{ fontSize: '9px' }}>
            PROXY
          </text>

          {/* Primary API */}
          <rect x="640" y="35" width="120" height="50" rx="8"
                fill="#1a1f2e"
                stroke={primaryPathActive ? '#00e676' : '#ff3b3b'}
                strokeWidth="1.5"
                style={{ filter: primaryPathActive ? 'drop-shadow(0 0 8px rgba(0, 230, 118, 0.2))' : 'none' }} />
          <text x="700" y="65" textAnchor="middle" className="traffic-flow__label"
                fill={primaryPathActive ? '#00e676' : '#ff3b3b'}>
            PRIMARY
          </text>

          {/* Secondary API */}
          <rect x="640" y="115" width="120" height="50" rx="8"
                fill="#1a1f2e"
                stroke={secondaryPathActive ? '#ffb347' : '#64748b'}
                strokeWidth="1.5"
                style={{ filter: secondaryPathActive ? 'drop-shadow(0 0 8px rgba(255, 179, 71, 0.2))' : 'none' }} />
          <text x="700" y="145" textAnchor="middle" className="traffic-flow__label"
                fill={secondaryPathActive ? '#ffb347' : '#64748b'}>
            SECONDARY
          </text>

          {/* Paths */}
          {/* Client → Sentinel */}
          <line x1="140" y1="100" x2="300" y2="100"
                stroke="#00f0ff" strokeWidth="2" strokeDasharray="none" opacity="0.6" />

          {/* Sentinel → Primary */}
          <line x1="450" y1="95" x2="640" y2="60"
                stroke={primaryPathActive ? '#00e676' : '#ff3b3b'}
                strokeWidth="2"
                strokeDasharray={primaryPathActive ? 'none' : '6,4'}
                opacity={primaryPathActive ? 0.6 : 0.2} />

          {/* Sentinel → Secondary */}
          <line x1="450" y1="105" x2="640" y2="140"
                stroke={secondaryPathActive ? '#ffb347' : '#64748b'}
                strokeWidth="2"
                strokeDasharray={secondaryPathActive ? 'none' : '6,4'}
                opacity={secondaryPathActive ? 0.6 : 0.2} />

          {/* X marker on primary when circuit is open */}
          {cState === 'open' && (
            <g transform="translate(540, 75)">
              <line x1="-8" y1="-8" x2="8" y2="8" stroke="#ff3b3b" strokeWidth="3" />
              <line x1="8" y1="-8" x2="-8" y2="8" stroke="#ff3b3b" strokeWidth="3" />
            </g>
          )}

          {/* Particle group will be populated by animation */}
        </svg>
      </div>
    </div>
  );
});

export default TrafficFlow;
