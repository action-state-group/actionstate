- The live pack compiler keeps no copy of capsule-engine's `mode`, `forward_verdict` or `holds_integration` sets; the
  engine's loader checks them, and the pack schema is tested against the engine's own constants (#3206).
