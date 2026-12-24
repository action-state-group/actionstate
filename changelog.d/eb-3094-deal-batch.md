- `deal offer` refuses a `to` that is neither null nor a public key (the word "null" included, and a missing `to`), and seals nothing (actionstate#3094).
- A shared deal copy is refused for a private word in a payload that also holds a non-printable byte (DEL, a C1 control, invalid UTF-8), which the check used to skip whole (actionstate#3027).
- **A held payment no longer sends a chat user to a command line.** When the deal's own check holds a
  payment over your rules, you see the updated card and your yes settles it. Only another check, or
  one that still asks after your yes, needs your signed approval, and the agent says so first
  (actionstate#3037).
