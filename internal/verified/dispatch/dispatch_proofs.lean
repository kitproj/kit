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

end internal.verified.dispatch
