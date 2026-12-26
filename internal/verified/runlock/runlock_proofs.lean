/-
Proofs of the contracts of package runlock.

go2lean made this file. `go2lean gen` adds a proof for each new
function; it does not change the proofs that are here.
-/
import internal.verified.runlock.runlock_gen

open Go2Lean Std.WP

namespace internal.verified.runlock

set_option maxRecDepth 100000 in
/-- No reachable state of the program that replace starts is deadlocked or panicked or has a data race. -/
theorem replace.safe : Conc.Safe replace.system :=
  Conc.cert_safe _ (conc_cert% replace.system) false (by decide +kernel)

set_option maxRecDepth 100000 in
/-- In each reachable state of the program that replace starts: `active <= 1`. -/
theorem replace.always_1 : Conc.Always replace.system (fun s => Conc.holds replace.invariant_1 s = true) :=
  Conc.cert_always _ (conc_cert% replace.system) false _ (by decide +kernel) (by decide +kernel)

end internal.verified.runlock
