/-
Proofs of the contracts of package completion.

go2lean made this file. `go2lean gen` adds a proof for each new
function; it does not change the proofs that are here.
-/
import internal.verified.completion.completion_gen

open Go2Lean Std.WP

namespace internal.verified.completion

theorem Fatal.correct : Fatal.spec := by
  intro t
  go_verify [Fatal]
go_spec Fatal.correct

theorem Complete.correct : Complete.spec := by
  intro t
  go_verify [Complete]
go_spec Complete.correct

theorem AllComplete.correct : AllComplete.spec := by
  intro requested
  vcgen [AllComplete]
  all_goals try (go_auto; done)
  go_norm
  -- The task at i is good, and the loop goes on: each j < i + 1 is i or before it.
  rename_i hgood hlt hinv _ _
  obtain ⟨hdec, hrange, hbefore, hret⟩ := hinv
  refine ⟨by omega, by omega, ?_, hret⟩
  intro j hj
  by_cases hji : j = i.toInt
  · subst hji; simp_all
  · exact hbefore j (by omega)
go_spec AllComplete.correct

theorem Finished.correct : Finished.spec := by
  intro requested
  vcgen [Finished]
  all_goals try (go_auto; done)
  go_norm
  -- The task at i is good, and the loop goes on: each j < i + 1 is i or before it.
  rename_i hgood hlt hinv _ _
  obtain ⟨hdec, hrange, hbefore, hret⟩ := hinv
  refine ⟨by omega, by omega, ?_, hret⟩
  intro j hj
  by_cases hji : j = i.toInt
  · subst hji; simp_all
  · exact hbefore j (by omega)
go_spec Finished.correct

end internal.verified.completion
