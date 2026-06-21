import React, { memo, useEffect, useRef, useState } from 'react';

/**
 * CircuitState — Visual circuit breaker state machine.
 *
 * Three nodes (Closed, Open, Half-Open) with arrows between them.
 * Active state glows with color coding.
 *
 * Only re-renders when circuit state actually changes (via React.memo).
 */
const CircuitState = memo(function CircuitState({ subscribe }) {
  const [state, setState] = useState('closed');
  const prevStateRef = useRef('closed');

  useEffect(() => {
    const unsubscribe = subscribe((data) => {
      if (data.circuit_state !== prevStateRef.current) {
        prevStateRef.current = data.circuit_state;
        setState(data.circuit_state);
      }
    });
    return unsubscribe;
  }, [subscribe]);

  const nodes = [
    { id: 'closed', label: 'Closed', stateKey: 'closed' },
    { id: 'open', label: 'Open', stateKey: 'open' },
    { id: 'half_open', label: 'Half-Open', stateKey: 'half_open' },
  ];

  return (
    <div className="card">
      <div className="card__title">Circuit Breaker State</div>
      <div className="circuit-state">
        <div className="circuit-nodes">
          {nodes.map((node, i) => (
            <React.Fragment key={node.id}>
              {i > 0 && <span className="circuit-arrow">→</span>}
              <div
                className={`circuit-node circuit-node--${node.id.replace('_', '-')} ${
                  state === node.stateKey ? 'circuit-node--active' : ''
                }`}
              >
                <div className="circuit-node__indicator" />
                <span className="circuit-node__label">{node.label}</span>
              </div>
            </React.Fragment>
          ))}
        </div>
      </div>
    </div>
  );
});

export default CircuitState;
