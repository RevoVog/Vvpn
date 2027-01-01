package tunnel

// State represents the lifecycle state of a tunnel.
type State int

const (
	StateOff State = iota
	StateStarting
	StateOn
	StateFailed
)

// String returns a human-readable uppercase label for State.
func (s State) String() string {
	switch s {
	case StateOff:
		return "OFF"
	case StateStarting:
		return "STARTING"
	case StateOn:
		return "ON"
	case StateFailed:
		return "FAILED"
	default:
		return "UNKNOWN"
	}
}

// Event represents an input to the tunnel state machine.
type Event int

const (
	EventCmdEnable Event = iota
	EventCmdDisable
	EventSingboxReady
	EventSingboxExited
	EventProbeOK
	EventProbeFail
	EventStartupTimeout
	EventConfigError
)

// Action represents a side effect the controller must perform after a transition.
type Action int

const (
	ActionStartSingbox Action = iota
	ActionStopSingbox
	ActionStartProbing
	ActionStopProbing
	ActionCancelStartupTimer
	ActionResetFailures
	ActionIncFailures
	ActionClearReason
	ActionLogIgnoredEnable
)

// Counters holds the failure-counting parameters read by Next.
type Counters struct {
	ConsecutiveFailures int
	MaxFailures         int
}

// Next is a pure transition function for Vvpn's fail-closed tunnel state machine.
// It returns the next State, the ordered Actions to run, and any new failure reason.
// An empty reason means "leave the existing reason unchanged" (unless ActionClearReason is returned).
func Next(s State, ev Event, c Counters, detail string) (State, []Action, string) {
	maxFail := c.MaxFailures
	if maxFail <= 0 {
		maxFail = 3
	}

	switch s {
	case StateOff:
		if ev == EventCmdEnable {
			return StateStarting, []Action{ActionClearReason, ActionResetFailures, ActionStartSingbox}, ""
		}
		return StateOff, nil, ""

	case StateStarting:
		switch ev {
		case EventCmdDisable:
			return StateOff, []Action{ActionCancelStartupTimer, ActionStopProbing, ActionStopSingbox, ActionResetFailures, ActionClearReason}, ""
		case EventSingboxReady:
			return StateStarting, []Action{ActionStartProbing}, ""
		case EventProbeOK:
			return StateOn, []Action{ActionCancelStartupTimer, ActionResetFailures}, ""
		case EventConfigError:
			if detail == "" {
				detail = "invalid sing-box config"
			}
			return StateFailed, []Action{ActionCancelStartupTimer, ActionStopProbing, ActionStopSingbox}, detail
		case EventSingboxExited:
			if detail == "" {
				detail = "sing-box exited unexpectedly during startup"
			}
			return StateFailed, []Action{ActionCancelStartupTimer, ActionStopProbing, ActionStopSingbox}, detail
		case EventStartupTimeout:
			if detail == "" {
				detail = "startup probe timed out"
			}
			return StateFailed, []Action{ActionCancelStartupTimer, ActionStopProbing, ActionStopSingbox}, detail
		default:
			return StateStarting, nil, ""
		}

	case StateOn:
		switch ev {
		case EventCmdDisable:
			return StateOff, []Action{ActionStopProbing, ActionStopSingbox, ActionResetFailures, ActionClearReason}, ""
		case EventProbeOK:
			return StateOn, []Action{ActionResetFailures}, ""
		case EventProbeFail:
			if c.ConsecutiveFailures+1 >= maxFail {
				if detail == "" {
					detail = "consecutive health probes failed"
				}
				return StateFailed, []Action{ActionIncFailures, ActionStopProbing, ActionStopSingbox}, detail
			}
			return StateOn, []Action{ActionIncFailures}, ""
		case EventSingboxExited:
			if detail == "" {
				detail = "sing-box exited unexpectedly"
			}
			return StateFailed, []Action{ActionStopProbing, ActionStopSingbox}, detail
		default:
			return StateOn, nil, ""
		}

	case StateFailed:
		switch ev {
		case EventCmdDisable:
			return StateOff, []Action{ActionResetFailures, ActionClearReason}, ""
		case EventCmdEnable:
			return StateFailed, []Action{ActionLogIgnoredEnable}, ""
		default:
			return StateFailed, nil, ""
		}
	}

	return s, nil, ""
}
