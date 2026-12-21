/-
Proofs of the contracts of package shutdown.

go2lean made this file. `go2lean gen` adds a proof for each new
function; it does not change the proofs that are here.
-/
import internal.verified.shutdown.shutdown_gen

open Go2Lean Std.WP

namespace internal.verified.shutdown

set_option maxRecDepth 100000 in
/-- Shutdown can unblock both producers and cannot return before their sends complete.
The bounded program has no reachable deadlock, panic, or data race. -/
theorem checkWait.safe : Conc.Safe checkWait.system :=
  Conc.cert_safe _ (conc_cert% checkWait.system) false (by decide +kernel)

end internal.verified.shutdown
