/-
Proofs of the contracts in Envvar.

go2lean made this file. `go2lean gen` adds a proof for each new
function; it does not change the proofs that are here.
-/
import internal.verified.envvar.envvar_gen

open Go2Lean Std.WP

namespace internal.verified.envvar

/-- The code compares a byte with `'='` (a `UInt8` equality); the contract says `.toNat = 61`.
This links the two so that `simp` and `grind` can use both. -/
@[simp] theorem u8_eq_61 (x : UInt8) : x = 61 ↔ x.toNat = 61 := by
  rw [← UInt8.toNat_inj]; simp

theorem IndexEq.correct : IndexEq.spec := by
  intro s
  vcgen [IndexEq]
  -- go_auto proves the conditions that are plain integer arithmetic; it leaves the others.
  all_goals (try go_auto)
  -- The one that is left: the invariant "no '=' before i" still holds for i + 1.
  -- The new index j < i + 1 is either an old one (j < i), or i itself, and byte i is not '='.
  all_goals (
    go_norm
    obtain ⟨_, ⟨_, _⟩, hj⟩ := ‹_ = _ ∧ _ ∧ _›
    refine ⟨by omega, ⟨by omega, by omega⟩, ?_⟩
    intro j hj'
    by_cases hji : j = i.toInt
    · subst hji; grind
    · exact hj j ⟨hj'.1, by omega⟩)
go_spec IndexEq.correct

end internal.verified.envvar
