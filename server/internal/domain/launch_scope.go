package domain

import "odea/shared/apiv3"

const CodeLaunchElsewhere apiv3.RefusalCode = "launch_elsewhere"

// The refusal reads the same whether or not the target machine exists: it is checked before anything is read about it.
func CheckLaunchScope(actor Actor, targetMachine string) *Refusal {
	switch actor.Kind {
	case ActorOperator:
		return nil
	case ActorSession:
		if targetMachine == actor.MachineName || actor.LaunchesElsewhere {
			return nil
		}
		return launchElsewhereRefusal()
	}
	return Forbidden(
		apiv3.CodeSessionRequired,
		"A launch is asked by an agent session, or by a person in the interface.",
		"Launch from a session (`odea spawn`), or from the interface.",
	)
}

func CheckSessionScope(actor Actor, machineID int64) *Refusal {
	if actor.Kind == ActorMachine && actor.MachineID != machineID {
		return Forbidden(
			apiv3.CodeForeignSession,
			"This session belongs to another machine.",
			"Use a session of that machine, or the interface.",
		)
	}
	return nil
}

func CheckHandoffScope(actor Actor, machineID int64) *Refusal {
	if ref := CheckSessionScope(actor, machineID); ref != nil {
		return ref
	}
	if actor.Kind == ActorSession && actor.MachineID != machineID && !actor.LaunchesElsewhere {
		return launchElsewhereRefusal()
	}
	return nil
}

func launchElsewhereRefusal() *Refusal {
	return Forbidden(
		CodeLaunchElsewhere,
		"The agents of this machine launch sessions on this machine only.",
		"Ask a session of the other machine, in a thread, to launch it; or the owner allows it on the card of your machine, in the interface (Machines, your machine, tab \"Rights & folders\", section \"Permissions\", \"Launch on the other machines\").",
	)
}
