package sessionhost

import (
	"fmt"
	"strings"
)

// WorkActivity is the shared observation used by status and exit readiness.
type WorkActivity struct {
	Foreground string
	// OwnTurn says the agent reports a turn of its own running, one Dinah sent
	// no prompt for (the adapter's async task of type turn).
	OwnTurn   bool
	Tasks     int
	Subagents int
	Detail    string
}

func (a WorkActivity) Busy() bool { return a.Foreground != "" || a.Tasks > 0 || a.Subagents > 0 }

func (s State) WorkActivity() WorkActivity {
	var out WorkActivity
	var name string
	for _, task := range s.Background {
		if !s.Open || s.Parked {
			break
		}
		if task.Type == "turn" && task.State == "running" {
			out.Foreground, out.OwnTurn = "Agent's own turn in progress", true
			continue
		}
		if task.Type == "subagent" {
			out.Subagents++
			continue
		}
		out.Tasks++
		if out.Tasks == 1 {
			name = task.Name
		} else {
			name = ""
		}
	}
	if s.Open && !s.Parked {
		out.Subagents += s.RunningSubagents
	}
	switch {
	case s.Working:
		out.Foreground = "Turn in progress"
	case s.Switching:
		out.Foreground = "Switching agent"
	case s.HasSteer:
		out.Foreground = "Steering pending"
	case len(s.Queued) > 0:
		out.Foreground = "Messages queued"
	}
	var parts []string
	if out.Tasks > 0 {
		word := "background task"
		if out.Tasks != 1 {
			word += "s"
		}
		parts = append(parts, fmt.Sprintf("%d %s", out.Tasks, word))
	}
	if out.Subagents > 0 {
		word := "subagent"
		if out.Subagents != 1 {
			word += "s"
		}
		parts = append(parts, fmt.Sprintf("%d %s", out.Subagents, word))
	}
	out.Detail = strings.Join(parts, ", ")
	if name != "" {
		out.Detail += ": " + name
	}
	return out
}

// LocalExec projects the observations owned by a conversation. The application
// layers its external failures, approvals and relay waits over this value.
// Both the immediate session publication and the aggregate use this projection.
func (s State) LocalExec() ChatExec {
	activity := s.WorkActivity()
	out := ChatExec{Tasks: activity.Tasks, Subagents: activity.Subagents}
	switch {
	case s.Switch != nil && s.Switch.Failed != "":
		out.State, out.Why = ExecStuck, "Switch failed: "+strings.TrimSpace(s.Switch.Failed)
	case s.Hold != nil:
		out.State, out.Why = ExecWaiting, "Context full"
	case s.Working:
		out.State, out.Why = ExecWorking, "Turn in progress"
	case activity.OwnTurn:
		out.State, out.Why = ExecWorking, "Agent's own turn in progress"
	case activity.Tasks > 0 || activity.Subagents > 0:
		out.State, out.Why = ExecBackground, activity.Detail
	case s.Switching:
		out.State, out.Why = ExecIdle, "Switching agent"
	case s.HasSteer:
		out.State, out.Why = ExecIdle, "Steering pending"
	case len(s.Queued) > 0:
		out.State, out.Why = ExecIdle, "Messages queued"
	default:
		out.State, out.Why = ExecIdle, "No work in progress"
	}
	return out
}
