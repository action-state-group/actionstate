- The Go modules take capsule-evidence/go v0.21.1 and agent-action-capsule/go v0.40.0 (which it requires), and the
  Python pins take capsule-evidence 0.32.0 and capsule-evidence-store 0.0.18. Two checks refuse more: a Bundle whose
  checkpoint states another log's `log_id` is refused also when the checkpoint is unsigned, and a disclosed value
  under a commitment mark passes only as its salt and value pair.
