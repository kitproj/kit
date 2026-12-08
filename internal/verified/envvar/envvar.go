// Package envvar holds verified logic for parsing NAME=value environment variable strings.
package envvar

// IndexEq returns the index of the first '=' in s, or -1 if there is none.
// EnvVar.Unstring splits at this index, so the name never contains '=' and the value may.
//
//lean:ensures result >= -1 && result < len(s)
//lean:ensures result == -1 ==> (forall j int :: (0 <= j && j < len(s) ==> s[j] != '='))
//lean:ensures result >= 0 ==> s[result] == '='
//lean:ensures result >= 0 ==> (forall j int :: (0 <= j && j < result ==> s[j] != '='))
func IndexEq(s string) int {
	i := 0
	//lean:invariant 0 <= i && i <= len(s)
	//lean:invariant forall j int :: (0 <= j && j < i ==> s[j] != '=')
	//lean:decreases len(s) - i
	for i < len(s) && s[i] != '=' {
		i++
	}
	if i == len(s) {
		return -1
	}
	return i
}
