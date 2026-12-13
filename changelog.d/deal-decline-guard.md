- `capsulectl deal decline --help` shows `--request-digest string` as the flag's
  placeholder, and retrying a held request that was answered with something other
  than a refusal gets an error instead of being signed again as a refusal (#1703).
