/-
Proofs of the contracts in Phase.

go2lean made this file. `go2lean gen` adds a proof for each new
function; it does not change the proofs that are here.
-/
import internal.verified.phase.phase_gen

open Go2Lean Std.WP

namespace internal.verified.phase

/-- Two string literals are equal exactly when their bytes are. With this, `simp` decides
that `"succeeded"` and `"running"` are different. -/
@[simp] theorem ofList_inj (a b : List UInt8) (ha : a.length < 2 ^ 63) (hb : b.length < 2 ^ 63) :
    GoString.ofList a ha = GoString.ofList b hb ↔ a = b := by
  simp [GoString.ofList]

theorem Blocked.correct : Blocked.spec := by
  intro phase isJob
  vcgen [Blocked]
  all_goals (try simp_all)
  all_goals (rcases ‹(_ ∨ _) ∨ _› with (h | h) | h <;> simp_all)
go_spec Blocked.correct

end internal.verified.phase
