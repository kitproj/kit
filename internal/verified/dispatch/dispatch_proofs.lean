/-
Proofs of the contracts of package dispatch.

go2lean made this file. `go2lean gen` adds a proof for each new
function; it does not change the proofs that are here.
-/
import internal.verified.dispatch.dispatch_gen

open Go2Lean Std.WP

namespace internal.verified.dispatch

set_option maxRecDepth 100000 in
/-- The production status methods are race-free in the two-parent model, and
the final assertion checks that exactly one child is dispatched. -/
theorem diamond.safe : Conc.Safe diamond.system :=
  Conc.cert_safe _ (conc_cert% diamond.system) false (by decide +kernel)

set_option maxRecDepth 100000 in
/-- In each reachable state of the program that diamond starts: `starts <= 1`. -/
theorem diamond.always_1 : Conc.Always diamond.system (fun s => Conc.holds diamond.invariant_1 s = true) :=
  Conc.cert_always _ (conc_cert% diamond.system) false _ (by decide +kernel) (by decide +kernel)

set_option maxRecDepth 100000 in
/-- No reachable state of the program that rerun starts is deadlocked or panicked or has a data race. -/
theorem rerun.safe : Conc.Safe rerun.system :=
  Conc.cert_safe _ (conc_cert% rerun.system) false (by decide +kernel)

set_option maxRecDepth 100000 in
/-- In each reachable state of the program that rerun starts: `starts <= 2`. -/
theorem rerun.always_1 : Conc.Always rerun.system (fun s => Conc.holds rerun.invariant_1 s = true) :=
  Conc.cert_always _ (conc_cert% rerun.system) false _ (by decide +kernel) (by decide +kernel)

theorem Blocked.correct : Blocked.spec := by
  intro phase isJob
  go_verify [Blocked]
go_spec Blocked.correct

theorem Ready.correct : Ready.spec := by
  intro parents
  vcgen [Ready]
  all_goals try (go_auto; done)
  go_norm
  -- Parent i does not block, and the loop goes on: each j < i + 1 is i or before it.
  rename_i blocked hfalse hblocked hlt hinv _ _
  obtain ⟨hdec, hrange, hbefore, hret⟩ := hinv
  refine ⟨by omega, by omega, ?_, hret⟩
  intro j hj
  by_cases hji : j = i.toInt
  · subst hji
    subst hfalse
    exact Classical.not_not.mp (fun h => Bool.false_ne_true (hblocked.mpr h))
  · exact hbefore j (by omega)
go_spec Ready.correct

theorem Fresh.correct : Fresh.spec := by
  intro parents last
  vcgen [Fresh]
  all_goals try (go_auto; done)
  go_norm
  -- Parent i has no new generation, and the loop goes on: each j < i + 1 is i or before it.
  rename_i lastGen hinv hlt hlast hle _ _ _ _ _
  obtain ⟨hdec, hrange, hbefore, hret⟩ := hinv
  refine ⟨by omega, by omega, ?_, hret⟩
  intro j hj
  by_cases hji : j = i.toInt
  · subst hji
    omega
  · exact hbefore j (by omega)
go_spec Fresh.correct

theorem Start.correct : Start.spec := by
  intro parents last dispatched fromParent
  go_verify [Start]
go_spec Start.correct

end internal.verified.dispatch
