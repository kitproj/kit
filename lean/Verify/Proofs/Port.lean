/-
Proofs of the contracts in Port.

go2lean made this file. `go2lean gen` adds a proof for each new
function; it does not change the proofs that are here.
-/
import Verify.Gen.Port

open Go2Lean Std.WP

namespace Verify.Port

theorem HostPort.correct : HostPort.spec := by
  intro containerPort hostPort
  go_verify [HostPort]
go_spec HostPort.correct

end Verify.Port
