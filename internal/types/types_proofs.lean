/-
Proofs of the contracts in Types.

go2lean made this file. `go2lean gen` adds a proof for each new
function; it does not change the proofs that are here.
-/
import internal.types.types_gen
import internal.verified.envvar.envvar_proofs

open Go2Lean Std.WP

namespace internal.types

-- v0.33 translates additional functions and expects a theorem for each one.
-- For functions with only a may_panic annotation, neither outcome carries a
-- postcondition. Keep this explicit instead of applying library lemmas that
-- demand bounds on formatting, encoding, or allocation.
private theorem allowsPanic {α : Type} (program : GoM α) :
    ⦃ True ⦄ program ⦃ fun _ => True; fun _ => True ⦄ := by
  constructor
  cases program <;> exact fun _ => True.intro

theorem Port.GetHostPort.correct : Port.GetHostPort.spec := by
  intro p
  go_verify [Port.GetHostPort]
go_spec Port.GetHostPort.correct

theorem Probe.GetSuccessThreshold.correct : Probe.GetSuccessThreshold.spec := by
  intro p
  go_verify [Probe.GetSuccessThreshold]
go_spec Probe.GetSuccessThreshold.correct

theorem Probe.GetFailureThreshold.correct : Probe.GetFailureThreshold.spec := by
  intro p
  go_verify [Probe.GetFailureThreshold]
go_spec Probe.GetFailureThreshold.correct

theorem Lifecycle.GetOnSuccess.correct : Lifecycle.GetOnSuccess.spec := by
  intro l
  go_verify [Lifecycle.GetOnSuccess]
go_spec Lifecycle.GetOnSuccess.correct

theorem Lifecycle.GetOnFailure.correct : Lifecycle.GetOnFailure.spec := by
  intro l
  go_verify [Lifecycle.GetOnFailure]
go_spec Lifecycle.GetOnFailure.correct

theorem Lifecycle.GetOnExit.correct : Lifecycle.GetOnExit.spec := by
  intro l
  go_verify [Lifecycle.GetOnExit]
go_spec Lifecycle.GetOnExit.correct

theorem EnvVar.String.correct : EnvVar.String.spec := by
  intro v
  apply allowsPanic
go_spec EnvVar.String.correct

theorem EnvVar.Unstring.correct : EnvVar.Unstring.spec := by
  intro v s
  go_verify [EnvVar.Unstring]
go_spec EnvVar.Unstring.correct

theorem EnvVar.MarshalJSON.correct : EnvVar.MarshalJSON.spec := by
  intro v
  apply allowsPanic
go_spec EnvVar.MarshalJSON.correct

theorem EnvVars.Environ.correct : EnvVars.Environ.spec := by
  intro v
  apply allowsPanic
go_spec EnvVars.Environ.correct

theorem HTTPGetAction.GetProto.correct : HTTPGetAction.GetProto.spec := by
  intro a
  apply allowsPanic
go_spec HTTPGetAction.GetProto.correct

theorem HTTPGetAction.URL.correct : HTTPGetAction.URL.spec := by
  intro a
  apply allowsPanic
go_spec HTTPGetAction.URL.correct

theorem parsePort.correct : parsePort.spec := by
  intro s
  go_verify [parsePort]
go_spec parsePort.correct

theorem HTTPGetAction.Unstring.correct : HTTPGetAction.Unstring.spec := by
  intro a s
  go_verify [HTTPGetAction.Unstring]
go_spec HTTPGetAction.Unstring.correct

theorem HTTPGetAction.GetPort.correct : HTTPGetAction.GetPort.spec := by
  intro a
  apply allowsPanic
go_spec HTTPGetAction.GetPort.correct

theorem HTTPGetAction.GetURL.correct : HTTPGetAction.GetURL.spec := by
  intro a
  apply allowsPanic
go_spec HTTPGetAction.GetURL.correct

theorem joinPath.correct : joinPath.spec := by
  intro dir path
  apply allowsPanic
go_spec joinPath.correct

theorem joinPaths.correct : joinPaths.spec := by
  intro dir paths
  apply allowsPanic
go_spec joinPaths.correct

theorem Port.Unstring.correct : Port.Unstring.spec := by
  intro p s
  apply allowsPanic
go_spec Port.Unstring.correct

theorem Port.String.correct : Port.String.spec := by
  intro p
  go_verify [Port.String]
go_spec Port.String.correct

theorem Port.MarshalJSON.correct : Port.MarshalJSON.spec := by
  intro p
  apply allowsPanic
go_spec Port.MarshalJSON.correct

theorem Ports.Len.correct : Ports.Len.spec := by
  intro p
  go_verify [Ports.Len]
go_spec Ports.Len.correct

theorem Ports.Less.correct : Ports.Less.spec := by
  intro p i j
  go_verify [Ports.Less]
go_spec Ports.Less.correct

theorem Ports.Swap.correct : Ports.Swap.spec := by
  intro p i j
  go_verify [Ports.Swap]
go_spec Ports.Swap.correct

theorem Ports.Map.correct : Ports.Map.spec := by
  intro p
  vcgen [Ports.Map]
  all_goals (try go_auto)
  next =>
    go_norm
    by_cases present : (m.get? p.data[i.toInt.toNat]!.ContainerPort).isSome <;> grind
go_spec Ports.Map.correct

theorem parseThreshold.correct : parseThreshold.spec := by
  intro q name
  go_verify [parseThreshold]
go_spec parseThreshold.correct

theorem TCPSocketAction.URL.correct : TCPSocketAction.URL.spec := by
  intro a
  go_verify [TCPSocketAction.URL]
go_spec TCPSocketAction.URL.correct

theorem Probe.GetPeriod.correct : Probe.GetPeriod.spec := by
  intro p
  go_verify [Probe.GetPeriod]
go_spec Probe.GetPeriod.correct

theorem Probe.GetInitialDelay.correct : Probe.GetInitialDelay.spec := by
  intro p
  go_verify [Probe.GetInitialDelay]
go_spec Probe.GetInitialDelay.correct

theorem Probe.URL.correct : Probe.URL.spec := by
  intro p
  apply allowsPanic
go_spec Probe.URL.correct

theorem Probe.String.correct : Probe.String.spec := by
  intro p
  apply allowsPanic
go_spec Probe.String.correct

theorem Probe.MarshalJSON.correct : Probe.MarshalJSON.spec := by
  intro p
  apply allowsPanic
go_spec Probe.MarshalJSON.correct

theorem Strings.String.correct : Strings.String.spec := by
  intro p
  apply allowsPanic
go_spec Strings.String.correct

theorem TaskType.normalize'.correct : TaskType.normalize'.spec := by
  intro t
  go_verify [TaskType.normalize']
go_spec TaskType.normalize'.correct

end internal.types
