/-
Proofs of the contracts in Types.

go2lean made this file. `go2lean gen` adds a proof for each new
function; it does not change the proofs that are here.
-/
import Verify.Gen.Types
import Verify.Proofs.Envvar

open Go2Lean Std.WP

namespace Verify.Types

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

end Verify.Types
