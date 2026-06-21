import useWebSocket from './hooks/useWebSocket';
import CircuitState from './components/CircuitState';
import StatsPanel from './components/StatsPanel';
import TrafficFlow from './components/TrafficFlow';
import RpsChart from './components/RpsChart';

/**
 * App — Main dashboard layout.
 *
 * Initializes the WebSocket connection and distributes the
 * subscribe function to child components. Each child subscribes
 * to data updates independently (imperative callbacks).
 */
export default function App() {
  const { connectionStatus, subscribe } = useWebSocket();

  return (
    <div className="dashboard">
      {/* Header */}
      <header className="header">
        <div>
          <h1 className="header__title">PROJECT SENTINEL</h1>
          <p className="header__subtitle">API Multiplexer · War Room Dashboard</p>
        </div>
        <div className="header__status">
          <span
            className={`status-dot ${connectionStatus === 'connected' ? 'status-dot--connected' : ''}`}
          />
          <span>{connectionStatus === 'connected' ? 'LIVE' : 'DISCONNECTED'}</span>
        </div>
      </header>

      {/* Top row: Circuit State + Stats */}
      <div className="grid-row grid-row--top">
        <CircuitState subscribe={subscribe} />
        <StatsPanel subscribe={subscribe} />
      </div>

      {/* Traffic flow visualization */}
      <div className="grid-row grid-row--full">
        <TrafficFlow subscribe={subscribe} />
      </div>

      {/* RPS Chart */}
      <div className="grid-row grid-row--full">
        <RpsChart subscribe={subscribe} />
      </div>
    </div>
  );
}
