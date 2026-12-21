package internal

// childEvent is the event that queueChildren sends for a child when a
// parent succeeds or becomes ready. A plain string event (a root task, a
// watched file, a restart) always starts a run.
type childEvent string
