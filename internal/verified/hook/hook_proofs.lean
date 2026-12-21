/-
Proofs of the contracts in Hook.

go2lean made this file. `go2lean gen` adds a proof for each new
function; it does not change the proofs that are here.
-/
import internal.verified.hook.hook_gen

open Go2Lean Std.WP

namespace internal.verified.hook

theorem ForTask.correct : ForTask.spec := by
  intro failed onSuccess onFailure
  go_verify [ForTask]
go_spec ForTask.correct

theorem ForGraph.correct : ForGraph.spec := by
  intro failed completed onSuccess onFailure
  go_verify [ForGraph]
go_spec ForGraph.correct

theorem GraphPhase.correct : GraphPhase.spec := by
  intro failed completed
  go_verify [GraphPhase]
go_spec GraphPhase.correct

end internal.verified.hook
