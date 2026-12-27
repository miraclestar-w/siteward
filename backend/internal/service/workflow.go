package service

// WorkflowChanged schedules cross-module follow-up after a successful business operation.
// The composition root supplies Wiki integration; the service owns when it fires.
type WorkflowChanged func(actor, reason string)
