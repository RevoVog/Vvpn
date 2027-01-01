package tunnel

import "testing"

func hasAction(actions []Action, target Action) bool {
	for _, a := range actions {
		if a == target {
			return true
		}
	}
	return false
}

func TestTransitions(t *testing.T) {
	// OFF -> STARTING
	ns, acts, _ := Next(StateOff, EventCmdEnable, Counters{MaxFailures: 3}, "")
	if ns != StateStarting || !hasAction(acts, ActionStartSingbox) {
		t.Fatalf("OFF+Enable: got (%v, %v)", ns, acts)
	}

	// STARTING + Ready -> STARTING + StartProbing
	ns, acts, _ = Next(StateStarting, EventSingboxReady, Counters{MaxFailures: 3}, "")
	if ns != StateStarting || !hasAction(acts, ActionStartProbing) {
		t.Fatalf("STARTING+Ready: got (%v, %v)", ns, acts)
	}

	// STARTING + ProbeOK -> ON
	ns, acts, _ = Next(StateStarting, EventProbeOK, Counters{MaxFailures: 3}, "")
	if ns != StateOn || !hasAction(acts, ActionCancelStartupTimer) {
		t.Fatalf("STARTING+ProbeOK: got (%v, %v)", ns, acts)
	}

	// STARTING + ConfigError/Exited/StartupTimeout -> FAILED + StopSingbox
	for _, ev := range []Event{EventConfigError, EventSingboxExited, EventStartupTimeout} {
		ns, acts, reason := Next(StateStarting, ev, Counters{MaxFailures: 3}, "")
		if ns != StateFailed || !hasAction(acts, ActionStopSingbox) || reason == "" {
			t.Fatalf("STARTING+%v: got (%v, %v, %q)", ev, ns, acts, reason)
		}
	}

	// ON + ProbeFail below threshold stays ON and increments
	ns, acts, _ = Next(StateOn, EventProbeFail, Counters{ConsecutiveFailures: 1, MaxFailures: 3}, "timeout")
	if ns != StateOn || !hasAction(acts, ActionIncFailures) {
		t.Fatalf("ON+ProbeFail(2/3): got (%v, %v)", ns, acts)
	}

	// ON + ProbeFail reaching threshold -> FAILED + StopSingbox
	ns, acts, reason := Next(StateOn, EventProbeFail, Counters{ConsecutiveFailures: 2, MaxFailures: 3}, "3 failures")
	if ns != StateFailed || !hasAction(acts, ActionStopSingbox) || reason != "3 failures" {
		t.Fatalf("ON+ProbeFail(3/3): got (%v, %v, %q)", ns, acts, reason)
	}

	// ON + ProbeOK resets failures
	ns, acts, _ = Next(StateOn, EventProbeOK, Counters{ConsecutiveFailures: 2, MaxFailures: 3}, "")
	if ns != StateOn || !hasAction(acts, ActionResetFailures) {
		t.Fatalf("ON+ProbeOK: got (%v, %v)", ns, acts)
	}

	// ON + SingboxExited -> FAILED
	ns, acts, _ = Next(StateOn, EventSingboxExited, Counters{MaxFailures: 3}, "killed")
	if ns != StateFailed || !hasAction(acts, ActionStopSingbox) {
		t.Fatalf("ON+Exited: got (%v, %v)", ns, acts)
	}

	// ON / STARTING + Disable -> OFF
	for _, st := range []State{StateOn, StateStarting} {
		ns, acts, _ = Next(st, EventCmdDisable, Counters{MaxFailures: 3}, "")
		if ns != StateOff || !hasAction(acts, ActionStopSingbox) || !hasAction(acts, ActionClearReason) {
			t.Fatalf("%v+Disable: got (%v, %v)", st, ns, acts)
		}
	}
}

func TestInvariants(t *testing.T) {
	// Invariant 1 & 3: FAILED never transitions to ON directly; Enable is a no-op.
	for _, ev := range []Event{EventCmdEnable, EventProbeOK, EventSingboxReady, EventProbeFail, EventSingboxExited, EventStartupTimeout, EventConfigError} {
		ns, acts, _ := Next(StateFailed, ev, Counters{MaxFailures: 3}, "x")
		if ns != StateFailed {
			t.Errorf("FAILED + %v transitioned to %v (must stay FAILED)", ev, ns)
		}
		if ev == EventCmdEnable && !hasAction(acts, ActionLogIgnoredEnable) {
			t.Errorf("FAILED + Enable should emit ActionLogIgnoredEnable")
		}
	}

	// Only Disable leaves FAILED and goes to OFF.
	ns, acts, _ := Next(StateFailed, EventCmdDisable, Counters{MaxFailures: 3}, "")
	if ns != StateOff || !hasAction(acts, ActionClearReason) {
		t.Fatalf("FAILED + Disable: got (%v, %v)", ns, acts)
	}
}
