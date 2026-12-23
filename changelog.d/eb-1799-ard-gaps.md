- ARD demo: a second purchase that would reuse an earlier assessment is now refused in plain words before anything is
  sent ("Ask me to assess the sellers again."), in both scenarios, instead of showing capsulectl's internal
  `deal admit` refusal (#2589). A decision another deal used is no longer swallowed by the demo's admit step.
- ARD demo: a failure on the sellers' MCP endpoints, the window tools, the stand-in registry and the hosted limits
  now carries the R1 failure object (`capsule-cli-result/v1`, #2469). MCP results keep their `REFUSED:` text first and
  carry the object beside it (a second block for the assistant in
  the window tools, the structured result on the sellers' endpoints); HTTP failure bodies are the object, with the same status codes.
  A buyer reads only whether to retry from a seller's object.
- ARD demo operator commands (`demo.py`, `setup.sh`, `countersigner.py`, `testbed.py`, `open-windows.py`): each failure in the
  ard-operator skill's Failures table now ends with the R1 failure object as the last line of stdout (#2591). Messages and exit codes are unchanged.
