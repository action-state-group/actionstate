### Fixed

- `capsulectl deal verify` reads the earlier and cadence checkpoints' `cose` as strict base64url, as it reads the bundle's checkpoint: a value wrapped with line breaks is now reported as malformed (#2643).
